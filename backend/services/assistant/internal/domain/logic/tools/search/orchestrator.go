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

// SearchInput 检索推荐端口入参：字符串字段由工具层去除首尾空白，领域侧不重复 trim；时间与金额由领域侧解析
type SearchInput struct {
	ConversationId    string          // 会话 ID，保留供收口阶段提交工作记忆
	UserId            int64           // 用户 ID，用于加载行为信号与记忆偏好
	Query             string          // 演出名或检索词等自由文本
	City              []string        // 城市名，可多个，任一命中即可
	Tags              []*vo.TagFilter // 标签条件
	DateFrom          string          // 起始时间，支持绝对与相对表述
	DateTo            string          // 截止时间，支持绝对与相对表述
	PriceMax          string          // 单张预算上限，元，十进制字符串
	ExcludeProgramIds []int64         // 相似推荐时排除的节目
	UnrestrictedKinds []enum.TagKind  // 本轮显式不限的标签维度
	SimilarCardLimit  int             // 相似推荐最多返回条数，非正取默认值
}

// SearchOutput 检索推荐端口出参：领域事实，视图差异由工具层投影产生
type SearchOutput struct {
	Hits               []*vo.ProgramHit  // 排序并截断后的命中
	WorkingMemory      *vo.WorkingMemory // 本轮工作记忆
	RankReasons        []*vo.RankReason  // 排序解释，与命中同序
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
	query          adapter.ProgramQueryClient // 节目检索端口
	signals        *SignalLoader              // 行为信号加载
	specs          *SpecAssembler             // 检索规格装配器
	filter         *ConstraintFilter          // 硬约束过滤器
	ranker         *Ranker                    // 七信号排序器
	relaxer        *Relaxer                   // 三级放宽器
	weights        *RankWeights               // 七信号排序权重
	dateWidenDays  int                        // 放宽时时间窗前后扩展天数
	hotCities      []string                   // 热门城市池
	searchLimit    int32                      // 初始检索条数
	searchMaxLimit int32                      // 翻倍重查上限
	minResults     int32                      // 过滤后可见节目数的供给阈值
	now            func() time.Time           // 注入时钟
}

var _ ProgramSearcher = (*Orchestrator)(nil)

// NewOrchestrator 构造检索推荐编排者；关键依赖缺失属于装配期错误。
// normalizer 为 nil 表示不解析标签与城市；searchLimit/maxLimit/minResults 非正时取默认值
func NewOrchestrator(query adapter.ProgramQueryClient, signals *SignalLoader,
	memory memory.PreferenceReader, normalizer adapter.TagNormalizer,
	weights *RankWeights, now func() time.Time, dateWidenDays int, hotCities []string,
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
		query:          query,
		signals:        signals,
		specs:          NewSpecAssembler(memory, normalizer),
		weights:        weights,
		dateWidenDays:  dateWidenDays,
		hotCities:      hotCities,
		searchLimit:    limit,
		searchMaxLimit: maxLimit,
		minResults:     threshold,
		now:            now,
		filter:         NewConstraintFilter(),
		ranker:         NewRanker(weights, now),
		relaxer:        NewRelaxer(dateWidenDays, hotCities),
	}
}

// defaultSimilarCardLimit 相似推荐默认返回条数
const defaultSimilarCardLimit = 5

// Search 执行检索：无锚点与解析失败均不阻断检索，产出领域结果
func (m *Orchestrator) Search(ctx context.Context, in *SearchInput) (*SearchOutput, error) {
	now := m.now()
	build, err := m.specs.Build(ctx, in, now)
	if err != nil {
		return nil, err
	}
	spec := build.Spec
	// 无锚点时 spec 各条件为空，program.SearchPrograms 全条件可选，直接取回已上架全集
	signals := m.signals.Load(ctx, in.UserId)

	if len(spec.ExcludeProgramIds) > 0 {
		return m.similar(ctx, build, signals, now, in.SimilarCardLimit)
	}

	passed, relaxation, err := m.runSearch(ctx, spec, now, m.minResults)
	if err != nil {
		return nil, err
	}
	rankInput := &RankInput{
		Hits:     passed,
		Spec:     spec,
		Favorite: signals.Favorite,
		Watch:    signals.Watch,
	}
	ranked, reasons := m.ranker.Rank(rankInput)
	ranked, reasons = m.finalizeRanking(ranked, reasons, spec, relaxation)
	return newOutput(ranked, reasons, relaxation, spec.ToWorkingMemory(now), build.Dropped), nil
}

// finalizeRanking 排序后处理：热门城市放宽时按本城优先稳定分组，再截断到本轮检索条数上界
func (m *Orchestrator) finalizeRanking(hits []*vo.ProgramHit, reasons []*vo.RankReason,
	spec *SearchSpec, relaxation *vo.Relaxation) ([]*vo.ProgramHit, []*vo.RankReason) {
	// 热门城市放宽时本城优先分组依据内部匹配值，未解析时回退原话
	if slices.ContainsFunc(relaxation.Steps, func(step *vo.RelaxStep) bool {
		return step.Dim == relaxHotCities
	}) {
		hits, reasons = groupMainCityFirst(hits, reasons, utils.Map(spec.QueryCities(), normalizeCity))
	}
	return utils.Limit(hits, m.searchLimit), utils.Limit(reasons, m.searchLimit)
}

// similar 相似推荐路径：先同艺人再同类型，排除当前节目并截断到上限；不参与阈值翻倍与放宽
func (m *Orchestrator) similar(ctx context.Context, build *SpecBuildResult,
	signals *BehaviorSignals, now time.Time, cardLimit int) (*SearchOutput, error) {
	spec := build.Spec
	artistTags := spec.selectTags(enum.TagKindArtist, enum.TagPolarityInclude)
	genreTags := spec.selectTags(enum.TagKindGenre, enum.TagPolarityInclude)

	if cardLimit <= 0 {
		cardLimit = defaultSimilarCardLimit
	}
	cardLimit = min(cardLimit, int(m.searchLimit))

	var (
		hits    []*vo.ProgramHit
		reasons []*vo.RankReason
	)
	selected := make([]int64, 0, cardLimit)
	collect := func(phaseSpec *SearchSpec) error {
		passed, _, err := m.runSearch(ctx, phaseSpec, now, 0)
		if err != nil {
			return err
		}
		ranked, phaseReasons := m.ranker.Rank(&RankInput{
			Hits:     passed,
			Spec:     phaseSpec,
			Favorite: signals.Favorite,
			Watch:    signals.Watch,
		})
		phaseHits := utils.Limit(ranked, cardLimit-len(hits))
		phaseReasons = utils.Limit(phaseReasons, len(phaseHits))
		hits = append(hits, phaseHits...)
		reasons = append(reasons, phaseReasons...)
		selected = append(selected, utils.Map(phaseHits, func(hit *vo.ProgramHit) int64 {
			return hit.ProgramId
		})...)
		return nil
	}

	if len(artistTags) > 0 {
		phaseSpec := spec.similarPhase(artistTags)
		if err := collect(phaseSpec); err != nil {
			return nil, err
		}
	}
	if len(hits) < cardLimit && len(genreTags) > 0 {
		phaseSpec := spec.similarPhase(genreTags)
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
	return newOutput(hits, reasons, metRelaxation(0), spec.ToWorkingMemory(now), build.Dropped), nil
}

// runSearch 下推检索并按阈值判定供给：低于阈值先翻倍重查到上限，仍不足才逐级放宽；
// minResults 为 0 表示不参与阈值调节（相似推荐），只按原条件检索一次
func (m *Orchestrator) runSearch(ctx context.Context, spec *SearchSpec, now time.Time,
	minResults int32) ([]*vo.ProgramHit, *vo.Relaxation, error) {
	plan := &SearchPlan{Spec: spec, QueryCities: spec.QueryCities(), PageSize: m.searchLimit}
	allowed := plan.allowedCities()
	hits, _, err := queryCities(ctx, m.query, spec, plan.QueryCities, m.searchLimit)
	if err != nil {
		return nil, nil, fmt.Errorf("检索节目: %w", err)
	}
	passed := m.filter.Filter(excludeHits(hits, spec.ExcludeProgramIds), spec, allowed, now)

	if minResults <= 0 || int32(len(passed)) >= minResults {
		return passed, metRelaxation(minResults), nil
	}
	doubled := min(m.searchLimit*2, m.searchMaxLimit)
	if doubled > m.searchLimit {
		retry, _, retryErr := queryCities(ctx, m.query, spec, plan.QueryCities, doubled)
		if retryErr != nil {
			logx.Errorf("assistant 翻倍重查失败，按首次结果继续: %v", retryErr)
		} else {
			passed = m.filter.Filter(excludeHits(retry, spec.ExcludeProgramIds), spec, allowed, now)
		}
		if int32(len(passed)) >= minResults {
			return passed, metRelaxation(minResults), nil
		}
	}

	result := m.relaxer.Apply(ctx, plan, m.query, m.filter, now, int(minResults), len(passed))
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

func newOutput(hits []*vo.ProgramHit, reasons []*vo.RankReason,
	relaxation *vo.Relaxation, workingMemory *vo.WorkingMemory, dropped []enum.Slot) *SearchOutput {
	return &SearchOutput{
		Hits:               hits,
		WorkingMemory:      workingMemory,
		RankReasons:        reasons,
		Relaxation:         relaxation,
		DroppedConstraints: dropped,
	}
}
