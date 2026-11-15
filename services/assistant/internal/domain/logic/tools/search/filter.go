package search

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// tagMatcher 标签匹配器：判定节目属性是否命中某个标签取值
type tagMatcher func(hit *vo.ProgramHit, value string) bool

// ConstraintFilter 硬约束过滤器：节目级原因剔除整卡，票档级原因只裁剪票档
type ConstraintFilter struct {
	handlers map[enum.TagKind]tagMatcher // 标签维度到匹配器的注册表
}

// NewConstraintFilter 构造过滤器并登记 genre/venue/artist 三类匹配器
func NewConstraintFilter() *ConstraintFilter {
	return &ConstraintFilter{
		handlers: map[enum.TagKind]tagMatcher{
			enum.TagKindGenre:  func(h *vo.ProgramHit, v string) bool { return h.MatchesGenre(v) },
			enum.TagKindVenue:  func(h *vo.ProgramHit, v string) bool { return h.MatchesVenue(v) },
			enum.TagKindArtist: func(h *vo.ProgramHit, v string) bool { return h.MatchesArtist(v) },
		},
	}
}

// Filter 按固定顺序短路判定并返回可见节目；票档级命中就地裁剪 hit.Categories
//
//	节目级顺序：not_on_sale → city_mismatch → tag_excluded_by_conversation → tag_excluded_by_memory；
//	票档级顺序：showtime_mismatch → sold_out → over_price_cap
//	节目级先于票档级
func (f *ConstraintFilter) Filter(hits []*vo.ProgramHit, spec *SearchSpec, allowedCities []string, now time.Time) []*vo.ProgramHit {
	if spec == nil {
		spec = &SearchSpec{}
	}
	passed := make([]*vo.ProgramHit, 0, len(hits))
	for _, hit := range hits {
		if f.judgeProgram(hit, spec, allowedCities, now) {
			continue
		}
		visible := make([]*vo.CategoryItem, 0, len(hit.Categories))
		for _, category := range hit.Categories {
			if f.judgeCategory(hit, category, spec) {
				continue
			}
			visible = append(visible, category)
		}
		// 所有票档都被裁剪的节目不再展示
		if len(visible) == 0 {
			continue
		}
		hit.Categories = visible
		passed = append(passed, hit)
	}
	return passed
}

// judgeProgram 节目级判定：命中任一条件即剔除整卡
func (f *ConstraintFilter) judgeProgram(hit *vo.ProgramHit, spec *SearchSpec, allowedCities []string, now time.Time) bool {
	// 零值开售时间视为已开售
	if hit.SaleStartTime.After(now) {
		return true
	}
	// 未指定允许城市集合时不做城市过滤
	if len(allowedCities) > 0 && !utils.ContainsEqualFold(allowedCities, hit.City) {
		return true
	}
	// 对话排除标签先于记忆排除标签
	if f.matchExcludeTag(hit, spec.Tags, enum.TagSourceConversation) {
		return true
	}
	return f.matchExcludeTag(hit, spec.Tags, enum.TagSourceMemory)
}

// matchExcludeTag 在指定来源的排除型标签中按顺序查找首个命中项，匹配取内部匹配值
func (f *ConstraintFilter) matchExcludeTag(hit *vo.ProgramHit, tags []vo.TagCondition, source enum.TagSource) bool {
	for _, tag := range tags {
		if tag.Polarity != enum.TagPolarityExclude || tag.Source != source {
			continue
		}
		if matcher, ok := f.handlers[tag.Kind]; ok && matcher(hit, tag.Match()) {
			return true
		}
	}
	return false
}

// judgeCategory 票档级判定：命中任一条件即裁剪该票档
func (f *ConstraintFilter) judgeCategory(hit *vo.ProgramHit, category *vo.CategoryItem, spec *SearchSpec) bool {
	if (spec.DateFrom != nil || spec.DateTo != nil) && !f.inDateWindow(hit, category, spec) {
		return true
	}
	if category.Remain <= 0 {
		return true
	}
	return spec.PriceMax != nil && category.Price != nil && category.Price.GreaterThan(*spec.PriceMax)
}

// inDateWindow 判定票档所属场次时间是否落在闭区间内；找不到场次视为不符
func (f *ConstraintFilter) inDateWindow(hit *vo.ProgramHit, category *vo.CategoryItem, spec *SearchSpec) bool {
	showTime, ok := hit.ShowTimeOf(category.ShowTimeId)
	if !ok {
		return false
	}
	if spec.DateFrom != nil && showTime.Before(*spec.DateFrom) {
		return false
	}
	if spec.DateTo != nil && showTime.After(*spec.DateTo) {
		return false
	}
	return true
}
