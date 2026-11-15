package search

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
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

// SearchPlan 放宽过程中的检索计划：后一步基于前一步的规格、允许城市集合与查询城市集合
type SearchPlan struct {
	Spec          *SearchSpec // 当前生效规格
	AllowedCities []string    // 允许城市集合，空表示不限
	QueryCities   []string    // 本次查询城市集合，空时默认取规格城市
	PageSize      int32       // 单次检索条数
}

// RelaxResult 放宽结果：通过节目、逐步放宽事实、结果状态与最终允许城市集合
type RelaxResult struct {
	Passed        []*vo.ProgramHit // 放宽后可见节目，全部步骤无命中时为 nil
	Steps         []*vo.RelaxStep  // 按执行顺序排列的已执行步骤
	Outcome       string           // met | exhausted | no_relaxable_dimension
	AllowedCities []string         // 放宽后允许的城市集合，空表示不限
}

// Relaxer 供给不足三级放宽：时间窗 → 类型偏好 → 城市圈，预算与避雷不放宽
type Relaxer struct {
	dateWidenDays int                 // 时间窗前后扩展天数
	metroCities   map[string][]string // 主城 → 邻城，键与取值均已归一
}

// NewRelaxer 构造放宽器；日期扩展天数小于 0 时按 0 处理，城市圈键与取值归一后忽略空白与大小写
func NewRelaxer(dateWidenDays int, metroCities map[string][]string) *Relaxer {
	return &Relaxer{dateWidenDays: max(dateWidenDays, 0), metroCities: normalizeMetroCities(metroCities)}
}

// Apply 按固定顺序逐级放宽，每步重查并过滤，达到阈值即停；
// threshold 为本轮供给阈值，startCount 为放宽起点的通过数；不可用步骤直接跳过
func (r *Relaxer) Apply(ctx context.Context, plan *SearchPlan, query adapter.ProgramQueryClient,
	filter *ConstraintFilter, now time.Time, threshold, startCount int) *RelaxResult {
	result := &RelaxResult{Steps: []*vo.RelaxStep{}, AllowedCities: slices.Clone(plan.AllowedCities)}

	plan = &SearchPlan{
		Spec:          plan.Spec.Clone(),
		AllowedCities: slices.Clone(plan.AllowedCities),
		QueryCities:   slices.Clone(plan.QueryCities),
		PageSize:      plan.PageSize,
	}
	if len(plan.QueryCities) == 0 && plan.Spec.QueryCity() != "" {
		plan.QueryCities = []string{plan.Spec.QueryCity()}
	}

	steps := []struct {
		name  string
		apply func(*SearchPlan) bool
	}{
		{relaxDateWindow, r.applyRelaxDateWindow},
		{relaxGenrePreference, r.applyRelaxGenrePreference},
		{relaxCityRing, r.applyRelaxCityRing},
	}

	passed := startCount
	attempted := false
	for _, step := range steps {
		if !step.apply(plan) {
			continue
		}
		attempted = true
		hits, applied, err := r.queryPlan(ctx, query, plan)
		if err != nil {
			// 单城检索失败：记录本步并停止，保留已应用维度
			result.Steps = append(result.Steps, newRelaxStep(step.name, passed, passed, plan))
			logx.Errorf("assistant 放宽 %s 重查失败: %v", step.name, err)
			result.Outcome = vo.RelaxOutcomeExhausted
			return result
		}
		// 全部城市检索失败视为该步未应用
		if !applied {
			continue
		}
		visible := filter.Filter(excludeHits(hits, plan.Spec.ExcludeProgramIds), plan.Spec, plan.AllowedCities, now)
		result.Steps = append(result.Steps, newRelaxStep(step.name, passed, len(visible), plan))
		result.AllowedCities = slices.Clone(plan.AllowedCities)
		if len(visible) > 0 {
			result.Passed = visible
		}
		passed = len(visible)
		if passed >= threshold {
			result.Outcome = vo.RelaxOutcomeMet
			return result
		}
	}
	if attempted {
		result.Outcome = vo.RelaxOutcomeExhausted
	} else {
		result.Outcome = vo.RelaxOutcomeNoRelaxableDimension
	}
	return result
}

// newRelaxStep 构造单步放宽事实：时间窗取放宽后的绝对时间，城市圈取参与检索的城市集合（主城在前）
func newRelaxStep(dim string, before, after int, plan *SearchPlan) *vo.RelaxStep {
	step := &vo.RelaxStep{Dim: dim, Before: before, After: after}
	switch dim {
	case relaxDateWindow:
		if plan.Spec.DateFrom != nil {
			step.DateFrom = utils.FormatDateTime(*plan.Spec.DateFrom)
		}
		if plan.Spec.DateTo != nil {
			step.DateTo = utils.FormatDateTime(*plan.Spec.DateTo)
		}
	case relaxCityRing:
		step.Cities = slices.Clone(plan.QueryCities)
	}
	return step
}

// queryPlan 按本次查询城市集合检索：单城失败直接返回错误，多城失败跳过该城市，全部失败时 applied 为 false
func (r *Relaxer) queryPlan(ctx context.Context, query adapter.ProgramQueryClient,
	plan *SearchPlan) (hits []*vo.ProgramHit, applied bool, err error) {
	if len(plan.QueryCities) <= 1 {
		city := ""
		if len(plan.QueryCities) == 1 {
			city = plan.QueryCities[0]
		}
		hits, err = query.SearchPrograms(ctx, buildProgramQuery(plan.Spec, city, plan.PageSize))
		return hits, err == nil, err
	}

	type cityResult struct {
		hits []*vo.ProgramHit
		ok   bool
	}
	results := make([]cityResult, len(plan.QueryCities))
	var wg sync.WaitGroup
	for i, city := range plan.QueryCities {
		wg.Add(1)
		go func(i int, city string) {
			defer wg.Done()
			cityHits, cityErr := query.SearchPrograms(ctx, buildProgramQuery(plan.Spec, city, plan.PageSize))
			if cityErr != nil {
				logx.Errorf("assistant 城市圈检索 %s 失败: %v", city, cityErr)
				return
			}
			results[i] = cityResult{hits: cityHits, ok: true}
		}(i, city)
	}
	wg.Wait()

	merged := make([]*vo.ProgramHit, 0)
	seen := make(map[int64]bool)
	for _, result := range results {
		if !result.ok {
			continue
		}
		applied = true
		for _, hit := range result.hits {
			if hit == nil || seen[hit.ProgramId] {
				continue
			}
			seen[hit.ProgramId] = true
			merged = append(merged, hit)
		}
	}
	if !applied {
		return nil, false, nil
	}
	return merged, true, nil
}

// applyRelaxDateWindow 时间窗前后各扩展 dateWidenDays 天；未配置扩展天数或没有时间窗时不适用
func (r *Relaxer) applyRelaxDateWindow(plan *SearchPlan) bool {
	if r.dateWidenDays <= 0 || (plan.Spec.DateFrom == nil && plan.Spec.DateTo == nil) {
		return false
	}
	widen := time.Duration(r.dateWidenDays) * 24 * time.Hour
	if plan.Spec.DateFrom != nil {
		from := plan.Spec.DateFrom.Add(-widen)
		plan.Spec.DateFrom = &from
	}
	if plan.Spec.DateTo != nil {
		to := plan.Spec.DateTo.Add(widen)
		plan.Spec.DateTo = &to
	}
	return true
}

// applyRelaxGenrePreference 去掉类型 include 标签；没有该维度正向标签时不适用
func (r *Relaxer) applyRelaxGenrePreference(plan *SearchPlan) bool {
	if !hasIncludeKind(plan.Spec.Tags, enum.TagKindGenre) {
		return false
	}
	plan.Spec.Tags = slices.DeleteFunc(plan.Spec.Tags, func(tag vo.TagCondition) bool {
		return tag.Kind == enum.TagKindGenre && tag.Polarity == enum.TagPolarityInclude
	})
	return true
}

// applyRelaxCityRing 把查询城市扩展为主城与其邻城；本轮城市（内部匹配值）未配置为主城时不适用
func (r *Relaxer) applyRelaxCityRing(plan *SearchPlan) bool {
	if len(plan.QueryCities) == 0 {
		return false
	}
	city := plan.Spec.QueryCity()
	neighbors := r.metroCities[normalizeCity(city)]
	if len(neighbors) == 0 {
		return false
	}
	cities := make([]string, 0, len(neighbors)+1)
	cities = append(cities, city)
	cities = append(cities, neighbors...)
	plan.QueryCities = cities
	plan.AllowedCities = slices.Clone(cities)
	return true
}

// normalizeMetroCities 归一城市圈配置：主城键与邻城取值去空白、转小写，空键与空值丢弃
func normalizeMetroCities(cities map[string][]string) map[string][]string {
	if len(cities) == 0 {
		return nil
	}
	out := make(map[string][]string, len(cities))
	for mainCity, neighbors := range cities {
		key := normalizeCity(mainCity)
		if key == "" {
			continue
		}
		for _, neighbor := range neighbors {
			if value := strings.TrimSpace(neighbor); value != "" {
				out[key] = append(out[key], value)
			}
		}
	}
	return out
}

// normalizeCity 城市名归一：去首尾空白并转小写
func normalizeCity(city string) string {
	return strings.ToLower(strings.TrimSpace(city))
}

// buildProgramQuery 把领域规格下推为 program 检索入参：include 标签、城市、时间窗与预算上限
func buildProgramQuery(spec *SearchSpec, city string, pageSize int32) *vo.ProgramQuery {
	return &vo.ProgramQuery{
		Keyword:     spec.Query,
		City:        city,
		DateFrom:    spec.DateFrom,
		DateTo:      spec.DateTo,
		PriceMax:    spec.PriceMax,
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
