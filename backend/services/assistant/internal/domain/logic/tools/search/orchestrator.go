// Package search 实现演出检索推荐流水线：规格合成、行为信号、硬约束过滤、三级供给调节与七信号排序
package search

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	defaultSearchLimit      = 20 // 默认初始检索条数
	defaultSearchMaxLimit   = 50 // 默认翻倍重查上限
	defaultSearchMinResults = 3  // 默认供给阈值
)

// 检索模式取值：search 为普通检索（缺省与未知值均按此处理），similar 为相似推荐
const (
	ModeSearch  = "search"
	ModeSimilar = "similar"
)

// NormalizeMode 归一检索模式：仅 similar 进入相似推荐，其余取值一律按普通检索处理
func NormalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), ModeSimilar) {
		return ModeSimilar
	}
	return ModeSearch
}

// SearchInput 检索推荐端口入参：字符串字段由工具层去除首尾空白，领域侧不重复 trim；时间与金额由领域侧解析
type SearchInput struct {
	ConversationId    string          // 会话 ID，保留供收口阶段提交工作记忆
	UserId            int64           // 用户 ID，用于加载行为信号与记忆偏好
	Query             string          // 演出名或检索词等自由文本
	Cities            []string        // 城市名，可多个，任一命中即可
	Tags              []*vo.TagFilter // 标签条件
	DateFrom          string          // 起始时间，支持绝对与相对表述
	DateTo            string          // 截止时间，支持绝对与相对表述
	PriceMax          string          // 单张预算上限，元，十进制字符串
	ExcludeProgramIds []int64         // 本轮排除的节目，仅作排除、不切换检索模式
	UnrestrictedKinds []enum.TagKind  // 本轮显式不限的标签维度
	Mode              string          // 检索模式：search 普通检索（默认）、similar 相似推荐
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
	relaxer        *Relaxer                   // 三级供给调节器
	weights        *RankWeights               // 七信号排序权重
	dateWidenDays  int                        // 时间窗扩大天数
	hotCities      []string                   // 热门城市池
	searchLimit    int                        // 初始检索条数
	searchMaxLimit int                        // 翻倍重查上限
	minResults     int                        // 过滤后可见节目数的供给阈值
	now            func() time.Time           // 注入时钟
}

var _ ProgramSearcher = (*Orchestrator)(nil)

// NewOrchestrator 构造检索推荐编排者；关键依赖缺失属于装配期错误。
// normalizer 为 nil 表示不解析标签与城市；searchLimit/maxLimit/minResults 非正时取默认值
func NewOrchestrator(query adapter.ProgramQueryClient, signals *SignalLoader,
	memory memory.PreferenceReader, normalizer adapter.TagNormalizer,
	weights *RankWeights, now func() time.Time, dateWidenDays int, hotCities []string,
	searchLimit, searchMaxLimit, minResults int) *Orchestrator {
	limit := searchLimit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	maxLimit := searchMaxLimit
	if maxLimit <= 0 {
		maxLimit = defaultSearchMaxLimit
	}
	threshold := minResults
	if threshold <= 0 {
		threshold = defaultSearchMinResults
	}
	filter := NewConstraintFilter()
	return &Orchestrator{
		query:          query,
		signals:        signals,
		specs:          NewSpecAssembler(memory, normalizer),
		weights:        weights,
		dateWidenDays:  dateWidenDays,
		hotCities:      hotCities,
		searchLimit:    limit,
		searchMaxLimit: max(maxLimit, limit),
		minResults:     threshold,
		now:            now,
		filter:         filter,
		ranker:         NewRanker(weights, now),
		relaxer:        NewRelaxer(query, filter, dateWidenDays, hotCities),
	}
}

// Search 执行检索：普通检索与相似推荐统一按阶段执行检索、排序、后处理并组装输出
func (m *Orchestrator) Search(ctx context.Context, in *SearchInput) (*SearchOutput, error) {
	now := m.now()
	build, err := m.specs.Build(ctx, in, now)
	if err != nil {
		return nil, err
	}
	spec := build.Spec
	// 无锚点时 spec 各条件为空，program.SearchPrograms 全条件可选，直接取回已上架全集
	signals := m.signals.Load(ctx, in.UserId)
	hits, reasons, relaxation, err := m.runStages(ctx, m.searchStages(spec, in.Mode), signals, now)
	if err != nil {
		return nil, err
	}
	hits, reasons = m.finalizeRanking(hits, reasons, spec, relaxation)
	return newOutput(hits, reasons, relaxation, spec.ToWorkingMemory(now), build.Dropped), nil
}

// searchStage 单个检索阶段：规格与供给阈值；普通检索仅一阶段，相似推荐按维度拆阶段
type searchStage struct {
	spec      *SearchSpec
	threshold int
}

// searchStages 构造检索阶段：普通检索为单阶段主流程；相似推荐先同艺人再同类型，均无标签时按当前规格检索一次
func (m *Orchestrator) searchStages(spec *SearchSpec, mode string) []searchStage {
	if mode != ModeSimilar {
		return []searchStage{{spec: spec, threshold: min(m.minResults, m.searchLimit)}}
	}
	artistTags := spec.selectTags(enum.TagKindArtist, enum.TagPolarityInclude)
	genreTags := spec.selectTags(enum.TagKindGenre, enum.TagPolarityInclude)
	var stages []searchStage
	if len(artistTags) > 0 {
		stages = append(stages, searchStage{spec: spec.similarPhase(artistTags)})
	}
	if len(genreTags) > 0 {
		stages = append(stages, searchStage{spec: spec.similarPhase(genreTags)})
	}
	if len(stages) == 0 {
		stages = append(stages, searchStage{spec: spec})
	}
	return stages
}

// runStages 顺序执行检索阶段并累积排序结果：多阶段在达到条数上限后停止，后续阶段排除已选节目
func (m *Orchestrator) runStages(ctx context.Context, stages []searchStage,
	signals *BehaviorSignals, now time.Time) ([]*vo.ProgramHit, []*vo.RankReason, *vo.Relaxation, error) {
	var (
		hits       []*vo.ProgramHit
		reasons    []*vo.RankReason
		relaxation *vo.Relaxation
	)
	for i, stage := range stages {
		if i > 0 && len(hits) >= m.searchLimit {
			break
		}
		spec := stage.spec
		if i > 0 {
			spec.ExcludeProgramIds = utils.AppendUnique(spec.ExcludeProgramIds, utils.Map(hits, func(hit *vo.ProgramHit) int64 {
				return hit.ProgramId
			})...)
		}
		passed, stageRelaxation, err := m.runSearch(ctx, spec, now, stage.threshold)
		if err != nil {
			return nil, nil, nil, err
		}
		relaxation = stageRelaxation
		ranked, stageReasons := m.ranker.Rank(&RankInput{
			Hits:     passed,
			Spec:     spec,
			Favorite: signals.Favorite,
			Watch:    signals.Watch,
		})
		hits = append(hits, ranked...)
		reasons = append(reasons, stageReasons...)
	}
	return hits, reasons, relaxation, nil
}

// finalizeRanking 排序后处理：热门城市扩大时按本城优先稳定分组，再截断到本轮检索条数上限
func (m *Orchestrator) finalizeRanking(hits []*vo.ProgramHit, reasons []*vo.RankReason,
	spec *SearchSpec, relaxation *vo.Relaxation) ([]*vo.ProgramHit, []*vo.RankReason) {
	// 热门城市扩大时本城优先分组
	if slices.ContainsFunc(relaxation.Steps, func(step *vo.RelaxStep) bool {
		return step.Dim == relaxHotCities
	}) {
		hits, reasons = groupMainCityFirst(hits, reasons, spec.Cities)
	}
	return utils.Limit(hits, m.searchLimit), utils.Limit(reasons, m.searchLimit)
}

// runSearch 下推检索并按阈值判定供给：低于阈值先翻倍重查到上限，仍不足才逐级扩大；
// 初始与供给调节按排除数扩页，minResults 为 0 表示不参与阈值调节，只按原条件检索一次
func (m *Orchestrator) runSearch(ctx context.Context, spec *SearchSpec,
	now time.Time, minResults int) ([]*vo.ProgramHit, *vo.Relaxation, error) {
	pageSize := min(m.searchLimit+len(spec.ExcludeProgramIds), m.searchMaxLimit)
	hits, err := m.query.SearchPrograms(ctx, buildProgramQuery(spec, pageSize))
	if err != nil {
		return nil, nil, fmt.Errorf("检索节目: %w", err)
	}
	passed := m.filter.Filter(hits, spec, now)

	if minResults <= 0 || len(passed) >= minResults {
		return passed, metRelaxation(minResults), nil
	}
	doubled := min(pageSize*2, m.searchMaxLimit)
	if doubled > pageSize {
		retry, retryErr := m.query.SearchPrograms(ctx, buildProgramQuery(spec, doubled))
		if retryErr != nil {
			logx.Errorf("assistant 翻倍重查失败，按首次结果继续: %v", retryErr)
		} else {
			passed = m.filter.Filter(retry, spec, now)
		}
		if len(passed) >= minResults {
			return passed, metRelaxation(minResults), nil
		}
	}

	result := m.relaxer.Apply(ctx, spec, pageSize, now, minResults, len(passed))
	relaxation := &vo.Relaxation{Threshold: minResults, Outcome: result.Outcome, Steps: result.Steps}
	if len(result.Passed) > 0 {
		return result.Passed, relaxation, nil
	}
	return passed, relaxation, nil
}

// metRelaxation 返回未触发供给调节时的供给事实：达到阈值且步骤为空数组
func metRelaxation(threshold int) *vo.Relaxation {
	return &vo.Relaxation{Threshold: threshold, Outcome: RelaxOutcomeMet, Steps: []*vo.RelaxStep{}}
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
