package search

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// FilteredOutModelLimit 模型视图过滤明细上限，超出部分只在 tool.result 事件中保留
const FilteredOutModelLimit = 20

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
			enum.TagKindGenre:  matchTagGenre,
			enum.TagKindVenue:  matchTagVenue,
			enum.TagKindArtist: matchTagArtist,
		},
	}
}

// Filter 按固定顺序短路判定并返回通过节目与全量过滤明细；票档级原因就地裁剪 hit.Categories
//
// 节目级顺序：not_on_sale → city_mismatch → tag_excluded_by_conversation → tag_excluded_by_memory；
// 票档级顺序：showtime_mismatch → sold_out → insufficient_remain → over_price_cap。
// 节目级先于票档级；同一对象命中多条原因只记首个。
func (f *ConstraintFilter) Filter(hits []*vo.ProgramHit, spec *vo.SearchSpec, allowedCities []string, now time.Time) ([]*vo.ProgramHit, []*vo.FilteredOutCard) {
	if spec == nil {
		spec = &vo.SearchSpec{}
	}
	passed := make([]*vo.ProgramHit, 0, len(hits))
	filteredOut := make([]*vo.FilteredOutCard, 0, len(hits))
	for _, hit := range hits {
		if card := f.judgeProgram(hit, spec, allowedCities, now); card != nil {
			filteredOut = append(filteredOut, card)
			continue
		}
		visible := make([]*vo.CategoryItem, 0, len(hit.Categories))
		for _, category := range hit.Categories {
			if reason := judgeCategory(hit, category, spec); reason != "" {
				filteredOut = append(filteredOut, &vo.FilteredOutCard{
					ProgramId:   hit.ProgramId,
					ProgramName: hit.Name,
					CategoryId:  category.CategoryId,
					ShowTimeId:  category.ShowTimeId,
					Reason:      reason,
				})
				continue
			}
			visible = append(visible, category)
		}
		// 所有票档都被裁剪的节目不再展示，但被裁剪票档的明细已全部记录
		if len(visible) == 0 {
			continue
		}
		hit.Categories = visible
		passed = append(passed, hit)
	}
	return passed, filteredOut
}

// judgeProgram 节目级判定，命中返回唯一原因明细，未命中返回 nil
func (f *ConstraintFilter) judgeProgram(hit *vo.ProgramHit, spec *vo.SearchSpec, allowedCities []string, now time.Time) *vo.FilteredOutCard {
	// 零值开售时间视为已开售
	if hit.SaleStartTime.After(now) {
		return &vo.FilteredOutCard{
			ProgramId:   hit.ProgramId,
			ProgramName: hit.Name,
			Reason:      enum.FilterReasonNotOnSale,
		}
	}
	// 未指定允许城市集合时不做城市过滤
	if len(allowedCities) > 0 && !cityAllowed(hit.City, allowedCities) {
		return &vo.FilteredOutCard{
			ProgramId:   hit.ProgramId,
			ProgramName: hit.Name,
			Reason:      enum.FilterReasonCityMismatch,
		}
	}
	// 匹配排除标签
	if kind, value, ok := f.matchExcludeTag(hit, spec.Tags, enum.TagSourceConversation); ok {
		return &vo.FilteredOutCard{
			ProgramId:   hit.ProgramId,
			ProgramName: hit.Name,
			Reason:      enum.FilterReasonTagExcludedByConversation,
			Dim:         kind,
			Value:       value,
		}
	}
	if kind, value, ok := f.matchExcludeTag(hit, spec.Tags, enum.TagSourceMemory); ok {
		return &vo.FilteredOutCard{
			ProgramId:   hit.ProgramId,
			ProgramName: hit.Name,
			Reason:      enum.FilterReasonTagExcludedByMemory,
			Dim:         kind,
			Value:       value,
		}
	}
	return nil
}

// matchExcludeTag 在指定来源的排除型标签中按顺序查找首个命中项
func (f *ConstraintFilter) matchExcludeTag(hit *vo.ProgramHit, tags []vo.TagCondition, source enum.TagSource) (enum.TagKind, string, bool) {
	for _, tag := range tags {
		if tag.Polarity == enum.TagPolarityExclude && tag.Source == source {
			matcher, ok := f.handlers[tag.Kind]
			if !ok || !matcher(hit, tag.Value) {
				continue
			}
		}
		return tag.Kind, tag.Value, true
	}
	return "", "", false
}

// cityAllowed 允许城市集合内忽略大小写与首尾空白匹配
func cityAllowed(city string, allowedCities []string) bool {
	target := strings.TrimSpace(city)
	return slices.ContainsFunc(allowedCities, func(allowed string) bool {
		return strings.EqualFold(strings.TrimSpace(allowed), target)
	})
}

// judgeCategory 票档级判定，命中返回原因码，未命中返回空串
func judgeCategory(hit *vo.ProgramHit, category *vo.CategoryItem, spec *vo.SearchSpec) enum.FilterReason {
	if (spec.DateFrom != nil || spec.DateTo != nil) && !inDateWindow(hit, category, spec) {
		return enum.FilterReasonShowtimeMismatch
	}
	if category.Remain <= 0 {
		return enum.FilterReasonSoldOut
	}
	if spec.PriceMax != nil && category.Price != nil && category.Price.GreaterThan(*spec.PriceMax) {
		return enum.FilterReasonOverPriceCap
	}
	return ""
}

// inDateWindow 判定票档所属场次时间是否落在闭区间内；找不到场次视为不符
func inDateWindow(hit *vo.ProgramHit, category *vo.CategoryItem, spec *vo.SearchSpec) bool {
	showTime, ok := lookupShowTime(hit.ShowTimes, category.ShowTimeId)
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

// lookupShowTime 按场次 ID 查找演出时间
func lookupShowTime(showTimes []*vo.ShowTimeBrief, showTimeId int64) (time.Time, bool) {
	for _, showTime := range showTimes {
		if showTime != nil && showTime.ShowTimeId == showTimeId {
			return showTime.ShowTime, true
		}
	}
	return time.Time{}, false
}

// matchTagGenre 类型标签：与类型切片任一相等（忽略大小写、去空白）
func matchTagGenre(hit *vo.ProgramHit, value string) bool {
	return matchTagValue(hit.Genres, value)
}

// matchTagVenue 场馆标签：与节目场馆包含匹配
func matchTagVenue(hit *vo.ProgramHit, value string) bool {
	return utils.ContainsFold(hit.Venue, strings.TrimSpace(value))
}

// matchTagArtist 艺人标签：与艺人切片任一相等（忽略大小写、去空白）
func matchTagArtist(hit *vo.ProgramHit, value string) bool {
	return matchTagValue(hit.Artists, value)
}

// matchTagValue 标签取值与候选切片任一相等（忽略大小写、去空白）；空取值不命中
func matchTagValue(candidates []string, value string) bool {
	target := strings.TrimSpace(value)
	if target == "" {
		return false
	}
	return slices.ContainsFunc(candidates, func(candidate string) bool {
		return strings.EqualFold(strings.TrimSpace(candidate), target)
	})
}

// ToCards 生成节目卡：可见票档按价格升序、场次时间升序、票档 ID 升序取首条
func ToCards(hits []*vo.ProgramHit) []*vo.ProgramCard {
	cards := make([]*vo.ProgramCard, 0, len(hits))
	for _, hit := range hits {
		categories := slices.DeleteFunc(slices.Clone(hit.Categories), func(category *vo.CategoryItem) bool {
			return category == nil
		})
		if len(categories) == 0 {
			continue
		}
		slices.SortFunc(categories, func(left, right *vo.CategoryItem) int {
			return compareCategoryPick(hit, left, right)
		})
		first := categories[0]
		minPrice := utils.ClonePointer(first.Price)
		showTime, _ := lookupShowTime(hit.ShowTimes, first.ShowTimeId)
		deepLink := fmt.Sprintf("/programs/%d?categoryId=%d", hit.ProgramId, first.CategoryId)
		cards = append(cards, &vo.ProgramCard{
			ProgramId:  hit.ProgramId,
			CategoryId: first.CategoryId,
			Title:      hit.Name,
			City:       hit.City,
			Venue:      hit.Venue,
			ShowTime:   utils.FormatDateTime(showTime),
			MinPrice:   minPrice,
			HasRemain:  first.Remain > 0,
			DeepLink:   deepLink,
		})
	}
	return cards
}

// compareCategoryPick 票档排序：价格升序（nil 最后）→ 场次时间升序（缺失最后）→ 票档 ID 升序
func compareCategoryPick(hit *vo.ProgramHit, left, right *vo.CategoryItem) int {
	if order := comparePrice(left.Price, right.Price); order != 0 {
		return order
	}
	if order := compareShowTime(hit, left.ShowTimeId, right.ShowTimeId); order != 0 {
		return order
	}
	return cmp.Compare(left.CategoryId, right.CategoryId)
}

// comparePrice 价格升序，nil 视为缺失排最后
func comparePrice(left, right *common.Decimal) int {
	switch {
	case left == nil && right == nil:
		return 0
	case left == nil:
		return 1
	case right == nil:
		return -1
	}
	return left.Cmp(*right)
}

// compareShowTime 场次时间升序，找不到场次排最后
func compareShowTime(hit *vo.ProgramHit, leftId, rightId int64) int {
	left, leftOk := lookupShowTime(hit.ShowTimes, leftId)
	right, rightOk := lookupShowTime(hit.ShowTimes, rightId)
	switch {
	case !leftOk && !rightOk:
		return 0
	case !leftOk:
		return 1
	case !rightOk:
		return -1
	}
	return left.Compare(right)
}

// TruncateFilteredOut 截断过滤明细，limit<=0 返回空切片
func TruncateFilteredOut(cards []*vo.FilteredOutCard, limit int) []*vo.FilteredOutCard {
	if limit <= 0 {
		return []*vo.FilteredOutCard{}
	}
	if len(cards) <= limit {
		return cards
	}
	return cards[:limit]
}
