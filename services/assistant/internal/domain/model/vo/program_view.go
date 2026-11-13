package vo

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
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

// CategoryItem 票档条目，携带所属场次与实时余量快照
type CategoryItem struct {
	CategoryId int64           `json:"categoryId"` // 票档 ID
	Name       string          `json:"name"`       // 票档名
	Price      *common.Decimal `json:"price"`      // 单价（元）
	Total      int32           `json:"total"`      // 票档总量
	Remain     int32           `json:"remain"`     // 实时余量
	ShowTimeId int64           `json:"showTimeId"` // 所属场次 ID
}

// ShowTimeBrief 场次条目，时间为内部视图，序列化边界统一转 UTC+8 字符串
type ShowTimeBrief struct {
	ShowTimeId int64     `json:"showTimeId"` // 场次 ID
	ShowTime   time.Time `json:"showTime"`   // 演出时间
}

// ProgramQuery assistant 侧的节目检索入参，已完成标签到检索维度的下推
type ProgramQuery struct {
	Keyword     string         `json:"keyword"`              // 标题子串
	City        string         `json:"city,omitempty"`       // 城市
	ProgramIds  []int64        `json:"programIds,omitempty"` // 按 ID 批量取回
	DateFrom    *time.Time     `json:"dateFrom,omitempty"`   // 演出时间下界
	DateTo      *time.Time     `json:"dateTo,omitempty"`     // 演出时间上界
	IncludeTags []TagCondition `json:"includeTags"`          // 下推的正向标签
	Page        int            `json:"page"`                 // 页码，从 1 起
	PageSize    int32          `json:"pageSize"`             // 每页条数
}
