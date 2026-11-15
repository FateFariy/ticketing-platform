// Package search 实现演出检索推荐流水线：规格合成、行为信号、硬约束过滤、三级放宽与七信号排序
package search

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	defaultSearchLimit      int32 = 20 // 默认初始检索条数
	defaultSearchMaxLimit   int32 = 50 // 默认翻倍重查上限
	defaultSearchMinResults int32 = 3  // 默认供给阈值
)

// SearchInput 检索推荐端口入参：模型可见条件保留原始文本，时间与金额由领域侧解析
type SearchInput struct {
	ConversationId    string        // 会话 ID，用于读写生效规格基线
	UserId            int64         // 用户 ID，用于加载行为信号与记忆偏好
	Query             string        // 演出名或检索词等自由文本
	City              string        // 城市名
	Tags              []vo.TagInput // 标签条件
	DateFrom          string        // 起始时间，支持绝对与相对表述
	DateTo            string        // 截止时间，支持绝对与相对表述
	PriceMax          string        // 单张预算上限，元，十进制字符串
	ExcludeProgramIds []int64       // 相似推荐时排除的节目
}

// SearchOutput 检索推荐端口出参：事件侧事实，视图差异由工具层投影产生
type SearchOutput struct {
	ProgramCards       []*vo.ProgramCard // 节目卡
	AppliedSpec        *vo.AppliedSpec   // 本轮生效条件
	RankReasons        []*vo.RankReason  // 排序解释，与节目卡同序
	Relaxation         *vo.Relaxation    // 本轮供给调节结果
	DroppedConstraints []enum.Slot       // 本轮被丢弃的约束槽位
}

// ProgramSearcher 检索能力契约：领域内部能力
type ProgramSearcher interface {
	// Search 按会话与用户身份执行本轮检索，返回领域结果
	Search(ctx context.Context, in *SearchInput) (*SearchOutput, error)
}

// Orchestrator 检索推荐编排者：实现本包 ProgramSearcher 契约，内部收口各流水线组件
type Orchestrator struct {
	Query          adapter.ProgramQueryClient // 节目检索端口
	Signals        *SignalLoader              // 行为信号加载
	Baselines      adapter.AppliedSpecStore   // 生效规格会话缓存
	Memory         memory.PreferenceReader    // 记忆偏好读取端口
	Normalizer     adapter.TagNormalizer      // 标签与城市归一端口，nil 表示不解析
	filter         *ConstraintFilter          // 硬约束过滤器
	ranker         *Ranker                    // 七信号排序器
	relaxer        *Relaxer                   // 三级放宽器
	Weights        *RankWeights               // 七信号排序权重
	DateWidenDays  int                        // 放宽时时间窗前后扩展天数
	MetroCities    map[string][]string        // 主城 → 邻城列表
	SearchLimit    int32                      // 初始检索条数
	SearchMaxLimit int32                      // 翻倍重查上限
	MinResults     int32                      // 过滤后可见节目数的供给阈值
	Now            func() time.Time           // 注入时钟
}

var _ ProgramSearcher = (*Orchestrator)(nil)

// NewOrchestrator 构造检索推荐编排者；关键依赖缺失属于装配期错误。
// normalizer 为 nil 表示检索入口不解析标签与城市；searchLimit/maxLimit/minResults 非正时取默认值
func NewOrchestrator(query adapter.ProgramQueryClient, signals *SignalLoader,
	baselines adapter.AppliedSpecStore, memory memory.PreferenceReader, normalizer adapter.TagNormalizer,
	weights *RankWeights, now func() time.Time, dateWidenDays int, metroCities map[string][]string,
	searchLimit, searchMaxLimit, minResults int32) *Orchestrator {
	limit := searchLimit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	maxLimit := searchMaxLimit
	if maxLimit <= 0 {
		maxLimit = defaultSearchMaxLimit
	}
	if maxLimit < limit {
		maxLimit = limit
	}
	threshold := minResults
	if threshold <= 0 {
		threshold = defaultSearchMinResults
	}
	return &Orchestrator{
		Query:          query,
		Signals:        signals,
		Baselines:      baselines,
		Memory:         memory,
		Normalizer:     normalizer,
		Weights:        weights,
		DateWidenDays:  dateWidenDays,
		MetroCities:    metroCities,
		SearchLimit:    limit,
		SearchMaxLimit: maxLimit,
		MinResults:     threshold,
		Now:            now,
		filter:         NewConstraintFilter(),
		ranker:         NewRanker(weights, now),
		relaxer:        NewRelaxer(dateWidenDays, metroCities),
	}
}

// similarCardLimit 相似推荐最大返回条数
const similarCardLimit = 5

// Search 执行检索：无锚点与解析失败均不阻断检索，产出领域结果
func (m *Orchestrator) Search(ctx context.Context, in *SearchInput) (*SearchOutput, error) {
	if in == nil {
		in = &SearchInput{}
	}
	now := m.Now()
	baseline := FromApplied(m.Baselines.Load(ctx, in.ConversationId))

	var memoryTags []vo.TagCondition
	if m.Memory != nil {
		memoryTags = m.Memory.Tags(ctx, in.UserId)
	}
	spec, dropped, err := BuildSpec(ctx, in, baseline, memoryTags, now, m.Normalizer)
	if err != nil {
		return nil, err
	}
	// 无锚点时 spec 各条件为空，program.SearchPrograms 全条件可选，直接取回已上架全集
	signals := m.Signals.Load(ctx, in.UserId)

	if len(spec.ExcludeProgramIds) > 0 {
		return m.similar(ctx, spec, dropped, signals, now)
	}

	passed, relaxation, err := m.runSearch(ctx, spec, now, m.MinResults)
	if err != nil {
		return nil, err
	}
	ranked, reasons := m.ranker.Rank(&RankInput{Hits: passed, Spec: spec, Favorite: signals.Favorite, Watch: signals.Watch})
	ranked, reasons = m.finalizeRanking(ranked, reasons, spec, relaxation)
	applied := spec.ToApplied()
	m.Baselines.Save(ctx, in.ConversationId, spec.ToBaseline())
	return newOutput(utils.Map(ranked, func(hit *vo.ProgramHit) *vo.ProgramCard {
		return hit.ToCard()
	}), reasons, relaxation, applied, dropped), nil
}

// finalizeRanking 排序后处理：城市圈放宽时按本城优先稳定分组，再截断到本轮检索条数上界
func (m *Orchestrator) finalizeRanking(hits []*vo.ProgramHit, reasons []*vo.RankReason,
	spec *SearchSpec, relaxation *vo.Relaxation) ([]*vo.ProgramHit, []*vo.RankReason) {
	// 城市圈放宽时主城优先分组依据内部匹配值，未解析时回退原话
	mainCity := ""
	if relaxation != nil && slices.ContainsFunc(relaxation.Steps, func(step *vo.RelaxStep) bool {
		return step.Dim == relaxCityRing
	}) {
		mainCity = spec.QueryCity()
	}
	return groupMainCityFirstAndTruncate(hits, reasons, mainCity, m.SearchLimit)
}

// similar 相似推荐路径：先同艺人再同类型，排除当前节目并截断 5 条；不参与阈值翻倍与放宽
func (m *Orchestrator) similar(ctx context.Context, spec *SearchSpec, dropped []enum.Slot,
	signals *BehaviorSignals, now time.Time) (*SearchOutput, error) {
	artistTags := selectTags(spec.Tags, enum.TagKindArtist, enum.TagPolarityInclude)
	genreTags := selectTags(spec.Tags, enum.TagKindGenre, enum.TagPolarityInclude)

	var (
		cards   []*vo.ProgramCard
		reasons []*vo.RankReason
	)
	selected := make([]int64, 0, similarCardLimit)
	collect := func(phaseSpec *SearchSpec) error {
		passed, _, err := m.runSearch(ctx, phaseSpec, now, 0)
		if err != nil {
			return err
		}
		ranked, phaseReasons := m.ranker.Rank(&RankInput{
			Hits: passed, Spec: phaseSpec, Favorite: signals.Favorite, Watch: signals.Watch,
		})
		phaseCards := utils.Map(ranked, func(hit *vo.ProgramHit) *vo.ProgramCard {
			return hit.ToCard()
		})
		remaining := similarCardLimit - len(cards)
		if len(phaseCards) > remaining {
			phaseCards = phaseCards[:remaining]
		}
		if len(phaseReasons) > len(phaseCards) {
			phaseReasons = phaseReasons[:len(phaseCards)]
		}
		cards = append(cards, phaseCards...)
		reasons = append(reasons, phaseReasons...)
		for _, card := range phaseCards {
			selected = append(selected, card.ProgramId)
		}
		return nil
	}

	if len(artistTags) > 0 {
		phaseSpec := similarPhaseSpec(spec, artistTags)
		if err := collect(phaseSpec); err != nil {
			return nil, err
		}
	}
	if len(cards) < similarCardLimit && len(genreTags) > 0 {
		phaseSpec := similarPhaseSpec(spec, genreTags)
		phaseSpec.ExcludeProgramIds = utils.AppendUnique(phaseSpec.ExcludeProgramIds, selected...)
		if err := collect(phaseSpec); err != nil {
			return nil, err
		}
	}
	if len(artistTags) == 0 && len(genreTags) == 0 {
		if err := collect(spec); err != nil {
			return nil, err
		}
	}
	return newOutput(cards, reasons, metRelaxation(0), spec.ToApplied(), dropped), nil
}

// runSearch 下推检索并按阈值判定供给：低于阈值先翻倍重查到上限，仍不足才逐级放宽；
// minResults 为 0 表示不参与阈值调节（相似推荐），只按原条件检索一次
func (m *Orchestrator) runSearch(ctx context.Context, spec *SearchSpec, now time.Time,
	minResults int32) ([]*vo.ProgramHit, *vo.Relaxation, error) {
	allowed := allowedCities(spec)
	hits, err := m.Query.SearchPrograms(ctx, buildProgramQuery(spec, spec.QueryCity(), m.SearchLimit))
	if err != nil {
		return nil, nil, fmt.Errorf("检索节目: %w", err)
	}
	passed := m.filter.Filter(excludeHits(hits, spec.ExcludeProgramIds), spec, allowed, now)

	if minResults <= 0 || int32(len(passed)) >= minResults {
		return passed, metRelaxation(minResults), nil
	}
	doubled := min(m.SearchLimit*2, m.SearchMaxLimit)
	if doubled > m.SearchLimit {
		retry, retryErr := m.Query.SearchPrograms(ctx, buildProgramQuery(spec, spec.QueryCity(), doubled))
		if retryErr != nil {
			logx.Errorf("assistant 翻倍重查失败，按首次结果继续: %v", retryErr)
		} else {
			passed = m.filter.Filter(excludeHits(retry, spec.ExcludeProgramIds), spec, allowed, now)
		}
		if int32(len(passed)) >= minResults {
			return passed, metRelaxation(minResults), nil
		}
	}

	result := m.relaxer.Apply(ctx, &SearchPlan{Spec: spec, AllowedCities: allowed, PageSize: m.SearchLimit},
		m.Query, m.filter, now, int(minResults), len(passed))
	relaxation := &vo.Relaxation{Threshold: int(minResults), Outcome: result.Outcome, Steps: result.Steps}
	if len(result.Passed) > 0 {
		return result.Passed, relaxation, nil
	}
	return passed, relaxation, nil
}

// metRelaxation 返回未发生放宽时的供给事实：达到阈值且步骤为空数组
func metRelaxation(threshold int32) *vo.Relaxation {
	return &vo.Relaxation{Threshold: int(threshold), Outcome: vo.RelaxOutcomeMet, Steps: []*vo.RelaxStep{}}
}

// newOutput 归一部分空切片并携带放宽事实
func newOutput(cards []*vo.ProgramCard, reasons []*vo.RankReason,
	relaxation *vo.Relaxation, applied *vo.AppliedSpec, dropped []enum.Slot) *SearchOutput {
	if cards == nil {
		cards = []*vo.ProgramCard{}
	}
	if reasons == nil {
		reasons = []*vo.RankReason{}
	}
	return &SearchOutput{
		ProgramCards:       cards,
		AppliedSpec:        applied,
		RankReasons:        reasons,
		Relaxation:         relaxation,
		DroppedConstraints: dropped,
	}
}

// allowedCities 未指定城市时返回 nil，表示不限城市；有城市时取内部匹配值
func allowedCities(spec *SearchSpec) []string {
	city := spec.QueryCity()
	if city == "" {
		return nil
	}
	return []string{city}
}

// selectTags 按维度与极性筛选标签；艺人的记忆偏好只参与排序，不作为相似推荐阶段条件
func selectTags(tags []vo.TagCondition, kind enum.TagKind, polarity enum.TagPolarity) []vo.TagCondition {
	out := make([]vo.TagCondition, 0, len(tags))
	for _, tag := range tags {
		if tag.Kind == kind && tag.Polarity == polarity {
			if kind == enum.TagKindArtist && tag.Source == enum.TagSourceMemory {
				continue
			}
			out = append(out, tag)
		}
	}
	return out
}

// similarPhaseSpec 以基础条件（城市、时间、预算、排除标签）为底，替换为单维度 include 标签
func similarPhaseSpec(spec *SearchSpec, tags []vo.TagCondition) *SearchSpec {
	phase := spec.Clone()
	kept := make([]vo.TagCondition, 0, len(spec.Tags))
	for _, tag := range spec.Tags {
		if tag.Polarity == enum.TagPolarityExclude ||
			(tag.Kind != enum.TagKindArtist && tag.Kind != enum.TagKindGenre) {
			kept = append(kept, tag)
		}
	}
	phase.Tags = append(kept, tags...)
	return phase
}
