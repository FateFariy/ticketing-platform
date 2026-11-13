package search

import (
	"context"
	"slices"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// 放宽维度取值域，顺序固定
const (
	relaxDateWindow      = "date_window"      // 时间窗前后扩展
	relaxGenrePreference = "genre_preference" // 去掉类型 include 标签
	relaxCityRing        = "city_ring"        // 同城扩展到城市圈
)

// SearchPlan 放宽过程中的检索计划：后一步基于前一步的规格与允许城市集合
type SearchPlan struct {
	Spec          *vo.SearchSpec // 当前生效规格
	AllowedCities []string       // 允许城市集合，空表示不限
	PageSize      int32          // 单次检索条数
}

// RelaxResult 放宽结果：通过节目、过滤明细、已实际应用的维度与最终允许城市集合
type RelaxResult struct {
	Passed        []*vo.ProgramHit
	FilteredOut   []*vo.FilteredOutCard
	Relaxed       []string
	AllowedCities []string
}

// Relaxer 无结果三级放宽：时间窗 → 类型偏好 → 城市圈，预算与避雷不放宽
type Relaxer struct {
	dateWidenDays int      // 时间窗前后扩展天数
	metroCities   []string // 可放宽的城市圈
}

// NewRelaxer 构造放宽器；日期扩展天数小于 0 时按 0 处理
func NewRelaxer(dateWidenDays int, metroCities []string) *Relaxer {
	return &Relaxer{dateWidenDays: max(dateWidenDays, 0), metroCities: slices.Clone(metroCities)}
}

// Apply 按固定顺序逐级放宽，每步重查并过滤，命中即返回；返回已实际应用的维度
func (r *Relaxer) Apply(ctx context.Context, plan *SearchPlan, query adapter.ProgramQueryClient,
	filter *ConstraintFilter, now time.Time) *RelaxResult {
	result := &RelaxResult{Relaxed: []string{}, AllowedCities: plan.AllowedCities}
	if plan.Spec == nil || query == nil || filter == nil {
		return result
	}
	current := plan.Spec.Clone()
	allowed := slices.Clone(plan.AllowedCities)

	steps := []struct {
		name  string
		apply func() bool
	}{
		{relaxDateWindow, func() bool {
			if current.DateFrom == nil && current.DateTo == nil {
				return false
			}
			widen := time.Duration(r.dateWidenDays) * 24 * time.Hour
			if current.DateFrom != nil {
				from := current.DateFrom.Add(-widen)
				current.DateFrom = &from
			}
			if current.DateTo != nil {
				to := current.DateTo.Add(widen)
				current.DateTo = &to
			}
			return true
		}},
		{relaxGenrePreference, func() bool {
			if !hasIncludeKind(current.Tags, enum.TagKindGenre) {
				return false
			}
			current.Tags = slices.DeleteFunc(current.Tags, func(tag vo.TagCondition) bool {
				return tag.Kind == enum.TagKindGenre && tag.Polarity == enum.TagPolarityInclude
			})
			return true
		}},
		{relaxCityRing, func() bool {
			if len(allowed) == 0 || len(r.metroCities) == 0 {
				return false
			}
			for _, city := range r.metroCities {
				if !slices.ContainsFunc(allowed, func(item string) bool { return item == city }) {
					allowed = append(allowed, city)
				}
			}
			return true
		}},
	}

	for _, step := range steps {
		if !step.apply() {
			continue
		}
		result.Relaxed = append(result.Relaxed, step.name)
		hits, err := query.SearchPrograms(ctx, buildProgramQuery(current, plan.PageSize))
		if err != nil {
			logx.Errorf("assistant 放宽 %s 重查失败: %v", step.name, err)
			return result
		}
		passed, filtered := filter.Filter(excludeHits(hits, current.ExcludeProgramIds), current, allowed, now)
		result.FilteredOut = filtered
		result.AllowedCities = slices.Clone(allowed)
		if len(passed) > 0 {
			result.Passed = passed
			return result
		}
	}
	return result
}

// buildProgramQuery 把领域规格下推为 program 检索入参：只下推 include 标签与城市、时间窗
func buildProgramQuery(spec *vo.SearchSpec, pageSize int32) *vo.ProgramQuery {
	if spec == nil {
		return &vo.ProgramQuery{Page: 1, PageSize: pageSize}
	}
	return &vo.ProgramQuery{
		Keyword:     spec.Query,
		City:        spec.City,
		DateFrom:    spec.DateFrom,
		DateTo:      spec.DateTo,
		IncludeTags: includeTags(spec.Tags),
		Page:        1,
		PageSize:    pageSize,
	}
}

// includeTags 过滤出正向标签，排除标签只在本地过滤；艺人的记忆偏好只参与排序，不下推为检索条件
func includeTags(tags []vo.TagCondition) []vo.TagCondition {
	out := make([]vo.TagCondition, 0, len(tags))
	for _, tag := range tags {
		if tag.Polarity != enum.TagPolarityInclude {
			continue
		}
		if tag.Kind == enum.TagKindArtist && tag.Source == enum.TagSourceMemory {
			continue
		}
		out = append(out, tag)
	}
	return out
}

// excludeHits 本地剔除相似推荐要求排除的节目
func excludeHits(hits []*vo.ProgramHit, programIds []int64) []*vo.ProgramHit {
	if len(programIds) == 0 {
		return hits
	}
	out := make([]*vo.ProgramHit, 0, len(hits))
	for _, hit := range hits {
		if hit != nil && !slices.Contains(programIds, hit.ProgramId) {
			out = append(out, hit)
		}
	}
	return out
}

// hasIncludeKind 判断标签集合中是否存在指定维度的正向标签
func hasIncludeKind(tags []vo.TagCondition, kind enum.TagKind) bool {
	return slices.ContainsFunc(tags, func(tag vo.TagCondition) bool {
		return tag.Kind == kind && tag.Polarity == enum.TagPolarityInclude
	})
}
