package vo

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
)

// ProgramHit 节目检索命中：program 服务返回的节目属性、场次与票档余量快照
type ProgramHit struct {
	ProgramId     int64            `json:"programId"`     // 节目 ID
	Name          string           `json:"name"`          // 节目名
	City          string           `json:"city"`          // 城市
	Venue         string           `json:"venue"`         // 场馆
	Artists       []string         `json:"artists"`       // 艺人
	Genres        []string         `json:"genres"`        // 类型
	Listed        bool             `json:"listed"`        // 是否上架
	MinPrice      *common.Decimal  `json:"minPrice"`      // 最低价（元）
	SaleStartTime time.Time        `json:"saleStartTime"` // 开售时间
	LimitPerUser  int32            `json:"limitPerUser"`  // 节目级限购，仅展示
	Categories    []*CategoryItem  `json:"categories"`    // 票档集合
	ShowTimes     []*ShowTimeBrief `json:"showTimes"`     // 场次集合
}

// ShowTimeOf 按场次 ID 返回演出时间，找不到场次返回 false
func (h *ProgramHit) ShowTimeOf(showTimeId int64) (time.Time, bool) {
	idx := slices.IndexFunc(h.ShowTimes, func(item *ShowTimeBrief) bool {
		return item.ShowTimeId == showTimeId
	})
	if idx < 0 {
		return time.Time{}, false
	}
	return h.ShowTimes[idx].ShowTime, true
}

// MatchesGenre 类型标签：与类型切片任一相等（忽略大小写、去空白）
func (h *ProgramHit) MatchesGenre(value string) bool {
	return utils.ContainsEqualFold(h.Genres, value)
}

// MatchesVenue 场馆标签：与节目场馆包含匹配（忽略大小写、去空白）
func (h *ProgramHit) MatchesVenue(value string) bool {
	return utils.ContainsFold(h.Venue, strings.TrimSpace(value))
}

// MatchesArtist 艺人标签：与艺人切片任一相等（忽略大小写、去空白）
func (h *ProgramHit) MatchesArtist(value string) bool {
	return utils.ContainsEqualFold(h.Artists, value)
}

// EarliestShowTime 取可见票档中最早的场次时间；找不到有效场次的票档返回 false
func (h *ProgramHit) EarliestShowTime() (time.Time, bool) {
	var earliest time.Time
	found := false
	for _, category := range h.Categories {
		showTime, ok := h.ShowTimeOf(category.ShowTimeId)
		if !ok || showTime.IsZero() {
			continue
		}
		if !found || showTime.Before(earliest) {
			earliest = showTime
			found = true
		}
	}
	return earliest, found
}

// ToCard 取可见票档中余量优先、价格最低、场次最早者生成节目卡；无有效票档返回 nil
func (h *ProgramHit) ToCard() *ProgramCard {
	categories := utils.Filter(h.Categories, func(c *CategoryItem) bool {
		return c != nil
	})
	if len(categories) == 0 {
		return nil
	}
	slices.SortFunc(categories, h.pickCategory)
	first := categories[0]
	showTime, _ := h.ShowTimeOf(first.ShowTimeId)
	return &ProgramCard{
		ProgramId:  h.ProgramId,
		CategoryId: first.CategoryId,
		Title:      h.Name,
		City:       h.City,
		Venue:      h.Venue,
		ShowTime:   utils.FormatDateTime(showTime),
		MinPrice:   utils.ClonePointer(first.Price),
		MaxPrice:   utils.ClonePointer(maxVisiblePrice(categories)),
		HasRemain:  first.Remain > 0,
		DeepLink:   fmt.Sprintf("/programs/%d?categoryId=%d", h.ProgramId, first.CategoryId),
	}
}

// maxVisiblePrice 取可见票档中的最高价；全部缺失价格时返回 nil
func maxVisiblePrice(categories []*CategoryItem) *common.Decimal {
	var maxPrice *common.Decimal
	for _, category := range categories {
		if category == nil || category.Price == nil {
			continue
		}
		if maxPrice == nil || category.Price.GreaterThan(*maxPrice) {
			maxPrice = category.Price
		}
	}
	return maxPrice
}

// pickCategory 票档优先序：余量优先，其次价格升序（缺失最后），最后场次更早
func (h *ProgramHit) pickCategory(left, right *CategoryItem) int {
	if left.Remain > 0 && right.Remain <= 0 {
		return -1
	}
	if right.Remain > 0 && left.Remain <= 0 {
		return 1
	}
	if c := compareDecimal(left.Price, right.Price); c != 0 {
		return c
	}
	if c := h.compareShowTime(left.ShowTimeId, right.ShowTimeId); c != 0 {
		return c
	}
	return cmp.Compare(left.CategoryId, right.CategoryId)
}

// compareShowTime 按场次 ID 比较演出时间升序；找不到场次的票档排最后
func (h *ProgramHit) compareShowTime(leftId, rightId int64) int {
	left, leftOk := h.ShowTimeOf(leftId)
	right, rightOk := h.ShowTimeOf(rightId)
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

// compareDecimal 价格升序比较；nil 视为无下限，排在末尾
func compareDecimal(left, right *common.Decimal) int {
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

// CategoryItem 票档条目，携带所属场次与实时余量快照
type CategoryItem struct {
	CategoryId int64           `json:"categoryId"` // 票档 ID
	ShowTimeId int64           `json:"showTimeId"` // 所属场次 ID
	Name       string          `json:"name"`       // 票档名
	Price      *common.Decimal `json:"price"`      // 单价（元）
	Total      int32           `json:"total"`      // 票档总量
	Remain     int32           `json:"remain"`     // 实时余量
}

// ShowTimeBrief 场次条目，时间为内部视图，序列化边界统一转 UTC+8 字符串
type ShowTimeBrief struct {
	ShowTimeId int64     `json:"showTimeId"` // 场次 ID
	ShowTime   time.Time `json:"showTime"`   // 演出时间
}

// ProgramQuery assistant 侧的节目检索入参，已完成标签到检索维度的下推
type ProgramQuery struct {
	Keyword     string          `json:"keyword"`              // 标题子串
	City        string          `json:"city,omitempty"`       // 城市
	ProgramIds  []int64         `json:"programIds,omitempty"` // 按 ID 批量取回
	DateFrom    *time.Time      `json:"dateFrom,omitempty"`   // 演出时间下界
	DateTo      *time.Time      `json:"dateTo,omitempty"`     // 演出时间上界
	PriceMax    *common.Decimal `json:"priceMax,omitempty"`   // 单张预算上限（元）
	IncludeTags []TagCondition  `json:"includeTags"`          // 下推的正向标签
	Page        int             `json:"page"`                 // 页码，从 1 起
	PageSize    int32           `json:"pageSize"`             // 每页条数
}
