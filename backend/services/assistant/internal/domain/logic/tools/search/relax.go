package search

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// 放宽结果状态取值
const (
	RelaxOutcomeMet                  = "met"                    // 达到阈值
	RelaxOutcomeExhausted            = "exhausted"              // 可用步骤执行完仍不足
	RelaxOutcomeNoRelaxableDimension = "no_relaxable_dimension" // 低于阈值但没有可用维度
)

// 放宽维度取值域，顺序固定
const (
	relaxDateWindow      = "date_window"      // 时间窗前后扩展
	relaxGenrePreference = "genre_preference" // 去掉类型 include 标签
	relaxHotCities       = "hot_cities"       // 扩展到热门城市池
)

// MaxQueryCities 单次检索参与的城市数上限，用户城市与热门城市放宽共用
const MaxQueryCities = 8

// RelaxResult 放宽结果：通过节目、逐步放宽事实与结果状态
type RelaxResult struct {
	Passed  []*vo.ProgramHit // 放宽后可见节目，全部步骤无命中时为 nil
	Steps   []*vo.RelaxStep  // 按执行顺序排列的已执行步骤
	Outcome string           // met | exhausted | no_relaxable_dimension
}

// Relaxer 供给不足三级放宽：时间窗 → 类型偏好 → 热门城市，预算与避雷不放宽
type Relaxer struct {
	query         adapter.ProgramQueryClient // 节目检索端口
	filter        *ConstraintFilter          // 硬约束过滤器
	dateWidenDays int                        // 时间窗前后扩展天数
	hotCities     []string                   // 热门城市池，已归一并封顶
}

// NewRelaxer 构造放宽器；日期扩展天数小于 0 时按 0 处理，热门城市去空白、忽略空值并截取前 MaxQueryCities 个
func NewRelaxer(query adapter.ProgramQueryClient, filter *ConstraintFilter, dateWidenDays int, hotCities []string) *Relaxer {
	return &Relaxer{
		query:         query,
		filter:        filter,
		dateWidenDays: max(dateWidenDays, 0),
		hotCities:     utils.Limit(utils.FilterBlank(hotCities), MaxQueryCities),
	}
}

// Apply 按固定顺序逐级放宽，每步重查并过滤，达到阈值即停；
// spec 为本轮生效规格，pageSize 为单次检索条数；threshold 为本轮供给阈值，startCount 为放宽起点的通过数；
// 放宽在 spec 的副本上进行，不污染调用方数据；不可用步骤直接跳过
func (r *Relaxer) Apply(ctx context.Context, spec *SearchSpec, pageSize int32, now time.Time, threshold, startCount int) *RelaxResult {
	spec = spec.Clone()
	result := &RelaxResult{Steps: []*vo.RelaxStep{}}

	steps := []struct {
		name  string
		apply func(*SearchSpec) bool
	}{
		{relaxDateWindow, r.applyRelaxDateWindow},
		{relaxGenrePreference, r.applyRelaxGenrePreference},
		{relaxHotCities, r.applyRelaxHotCities},
	}

	passed := startCount
	attempted := false
	for _, step := range steps {
		if !step.apply(spec) {
			continue
		}
		attempted = true
		hits, err := r.query.SearchPrograms(ctx, buildProgramQuery(spec, pageSize))
		if err != nil {
			// 单次多城检索失败视为该步未应用，不记录该步并停止放宽
			logx.Errorf("assistant 放宽 %s 重查失败: %v", step.name, err)
			result.Outcome = RelaxOutcomeExhausted
			return result
		}
		visible := r.filter.Filter(excludeHits(hits, spec.ExcludeProgramIds), spec, now)
		result.Steps = append(result.Steps, newRelaxStep(step.name, passed, len(visible), spec))
		if len(visible) > 0 {
			result.Passed = visible
		}
		passed = len(visible)
		if passed >= threshold {
			result.Outcome = RelaxOutcomeMet
			return result
		}
	}
	if attempted {
		result.Outcome = RelaxOutcomeExhausted
	} else {
		result.Outcome = RelaxOutcomeNoRelaxableDimension
	}
	return result
}

// newRelaxStep 构造单步放宽事实：时间窗取放宽后的绝对时间，热门城市取参与检索的城市集合（原城市在前）
func newRelaxStep(dim string, before, after int, spec *SearchSpec) *vo.RelaxStep {
	step := &vo.RelaxStep{Dim: dim, Before: before, After: after}
	switch dim {
	case relaxDateWindow:
		if spec.DateFrom != nil {
			step.DateFrom = utils.FormatDateTime(*spec.DateFrom)
		}
		if spec.DateTo != nil {
			step.DateTo = utils.FormatDateTime(*spec.DateTo)
		}
	case relaxHotCities:
		step.Cities = slices.Clone(spec.Cities)
	}
	return step
}

// applyRelaxDateWindow 时间窗前后各扩展 dateWidenDays 天；未配置扩展天数或没有时间窗时不适用
func (r *Relaxer) applyRelaxDateWindow(spec *SearchSpec) bool {
	if r.dateWidenDays <= 0 || (spec.DateFrom == nil && spec.DateTo == nil) {
		return false
	}
	widen := time.Duration(r.dateWidenDays) * 24 * time.Hour
	if spec.DateFrom != nil {
		from := spec.DateFrom.Add(-widen)
		spec.DateFrom = &from
	}
	if spec.DateTo != nil {
		to := spec.DateTo.Add(widen)
		spec.DateTo = &to
	}
	return true
}

// applyRelaxGenrePreference 去掉类型 include 标签；没有该维度正向标签时不适用
func (r *Relaxer) applyRelaxGenrePreference(spec *SearchSpec) bool {
	if !hasIncludeKind(spec.Tags, enum.TagKindGenre) {
		return false
	}
	spec.Tags = slices.DeleteFunc(spec.Tags, func(tag *vo.TagCondition) bool {
		return tag.Kind == enum.TagKindGenre && tag.Polarity == enum.TagPolarityInclude
	})
	return true
}

// applyRelaxHotCities 把检索城市扩展到热门城市池；用户城市在前，总数封顶 MaxQueryCities
func (r *Relaxer) applyRelaxHotCities(spec *SearchSpec) bool {
	if len(r.hotCities) == 0 {
		return false
	}
	cities := append(slices.Clone(spec.Cities), r.hotCities...)
	spec.Cities = utils.Limit(utils.Distinct(cities), MaxQueryCities)
	return true
}

// normalizeCity 城市名归一：去首尾空白并转小写
func normalizeCity(city string) string {
	return strings.ToLower(strings.TrimSpace(city))
}

// buildProgramQuery 把领域规格下推为 program 检索入参：include 标签、城市集合、时间窗与预算上限
func buildProgramQuery(spec *SearchSpec, pageSize int32) *vo.ProgramQuery {
	return &vo.ProgramQuery{
		Keyword:     spec.Query,
		Cities:      spec.Cities,
		DateFrom:    spec.DateFrom,
		DateTo:      spec.DateTo,
		PriceMax:    spec.PriceMax,
		IncludeTags: includeTags(spec.Tags),
		Page:        1,
		PageSize:    pageSize,
	}
}

// excludeHits 本地剔除相似推荐要求排除的节目
func excludeHits(hits []*vo.ProgramHit, programIds []int64) []*vo.ProgramHit {
	return utils.Filter(hits, func(hit *vo.ProgramHit) bool {
		return !slices.Contains(programIds, hit.ProgramId)
	})
}
