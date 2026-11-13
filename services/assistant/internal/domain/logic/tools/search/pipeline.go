package search

import (
	"context"
	"fmt"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// similarCardLimit 相似推荐最大返回条数
const similarCardLimit = 5

// Search 执行检索：无锚点与解析失败均不阻断检索，产出领域结果
func (m *Manager) Search(ctx context.Context, in *vo.SearchInput) (*vo.SearchOutput, error) {
	if in == nil {
		in = &vo.SearchInput{}
	}
	now := m.Now()
	baseline := m.Baselines.Load(ctx, in.ConversationId).ToSpec()

	var memoryTags []vo.TagCondition
	if m.Memory != nil {
		memoryTags = m.Memory.Tags(ctx, in.UserId)
	}
	spec, dropped, err := BuildSpec(in, baseline, memoryTags, now)
	if err != nil {
		return nil, err
	}
	// 无锚点时 spec 各条件为空，program.SearchPrograms 全条件可选，直接取回已上架全集
	tags, normalized := m.normalizer.Normalize(ctx, spec.Tags, spec.City)
	spec.Tags = tags
	signals := m.Signals.Load(ctx, in.UserId)

	if len(spec.ExcludeProgramIds) > 0 {
		return m.similar(ctx, spec, dropped, signals, normalized, now)
	}

	passed, filtered, relaxed, err := m.runSearch(ctx, spec, allowedCities(spec), now)
	if err != nil {
		return nil, err
	}
	ranked, reasons := m.ranker.Rank(&RankInput{Hits: passed, Spec: spec, Favorite: signals.Favorite, Watch: signals.Watch})
	applied := spec.ToApplied()
	m.Baselines.Save(ctx, in.ConversationId, spec.ToBaseline())
	return newOutput(ToCards(ranked), reasons, filtered, relaxed, applied, dropped, normalized), nil
}

// similar 相似推荐路径：先同艺人再同类型，排除当前节目并截断 5 条
func (m *Manager) similar(ctx context.Context, spec *vo.SearchSpec, dropped []enum.Slot,
	signals *vo.BehaviorSignals, normalized *bool, now time.Time) (*vo.SearchOutput, error) {
	artistTags := selectTags(spec.Tags, enum.TagKindArtist, enum.TagPolarityInclude)
	genreTags := selectTags(spec.Tags, enum.TagKindGenre, enum.TagPolarityInclude)

	var (
		cards    []*vo.ProgramCard
		reasons  []*vo.RankReason
		filtered []*vo.FilteredOutCard
		relaxed  []string
	)
	selected := make([]int64, 0, similarCardLimit)
	collect := func(phaseSpec *vo.SearchSpec) error {
		passed, phaseFiltered, phaseRelaxed, err := m.runSearch(ctx, phaseSpec, allowedCities(phaseSpec), now)
		if err != nil {
			return err
		}
		ranked, phaseReasons := m.ranker.Rank(&RankInput{
			Hits: passed, Spec: phaseSpec, Favorite: signals.Favorite, Watch: signals.Watch,
		})
		phaseCards := ToCards(ranked)
		remaining := similarCardLimit - len(cards)
		if len(phaseCards) > remaining {
			phaseCards = phaseCards[:remaining]
		}
		if len(phaseReasons) > len(phaseCards) {
			phaseReasons = phaseReasons[:len(phaseCards)]
		}
		cards = append(cards, phaseCards...)
		reasons = append(reasons, phaseReasons...)
		filtered = append(filtered, phaseFiltered...)
		relaxed = utils.AppendUnique(relaxed, phaseRelaxed...)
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
	return newOutput(cards, reasons, filtered, relaxed, spec.ToApplied(), dropped, normalized), nil
}

// runSearch 下推检索并执行过滤：空结果先翻倍重查一次，仍为空才进入三级放宽
func (m *Manager) runSearch(ctx context.Context, spec *vo.SearchSpec, allowed []string, now time.Time) (
	[]*vo.ProgramHit, []*vo.FilteredOutCard, []string, error) {
	hits, err := m.Query.SearchPrograms(ctx, buildProgramQuery(spec, m.SearchLimit))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("检索节目: %w", err)
	}
	passed, filtered := m.filter.Filter(excludeHits(hits, spec.ExcludeProgramIds), spec, allowed, now)

	if len(passed) == 0 {
		doubled := min(m.SearchLimit*2, m.SearchMaxLimit)
		if doubled > m.SearchLimit {
			retry, retryErr := m.Query.SearchPrograms(ctx, buildProgramQuery(spec, doubled))
			if retryErr != nil {
				logx.Errorf("assistant 翻倍重查失败，按首次结果继续: %v", retryErr)
			} else {
				passed, filtered = m.filter.Filter(excludeHits(retry, spec.ExcludeProgramIds), spec, allowed, now)
			}
		}
	}

	var relaxed []string
	if len(passed) == 0 {
		result := m.relaxer.Apply(ctx, &SearchPlan{Spec: spec, AllowedCities: allowed, PageSize: m.SearchLimit},
			m.Query, m.filter, now)
		if len(result.Relaxed) > 0 {
			passed, filtered, relaxed = result.Passed, result.FilteredOut, result.Relaxed
		} else {
			relaxed = result.Relaxed
		}
	}
	return passed, filtered, relaxed, nil
}

// newOutput 归一部分空切片并派生模型侧截断明细，保证事件侧保留全量
func newOutput(cards []*vo.ProgramCard, reasons []*vo.RankReason, filtered []*vo.FilteredOutCard,
	relaxed []string, applied *vo.AppliedSpec, dropped []enum.Slot, normalized *bool) *vo.SearchOutput {
	if cards == nil {
		cards = []*vo.ProgramCard{}
	}
	if reasons == nil {
		reasons = []*vo.RankReason{}
	}
	if relaxed == nil {
		relaxed = []string{}
	}
	return &vo.SearchOutput{
		ProgramCards:       cards,
		FilteredOut:        filtered,
		ModelFilteredOut:   TruncateFilteredOut(filtered, FilteredOutModelLimit),
		AppliedSpec:        applied,
		RankReasons:        reasons,
		Relaxed:            relaxed,
		DroppedConstraints: dropped,
		Normalized:         normalized,
	}
}

// allowedCities 未指定城市时返回 nil，表示不限城市
func allowedCities(spec *vo.SearchSpec) []string {
	if spec == nil || spec.City == "" {
		return nil
	}
	return []string{spec.City}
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
func similarPhaseSpec(spec *vo.SearchSpec, tags []vo.TagCondition) *vo.SearchSpec {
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
