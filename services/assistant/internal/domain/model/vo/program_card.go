package vo

import "github.com/swiftbit/ticketing-platform/pkg/common"

// ProgramCard 节目卡片：前端展示与工具结果共用的精简视图
type ProgramCard struct {
	ProgramId  int64           `json:"programId"`
	CategoryId int64           `json:"categoryId"`
	Title      string          `json:"title"`
	City       string          `json:"city"`
	Venue      string          `json:"venue"`
	ShowTime   string          `json:"showTime"` // 演出时间，格式 YYYY-MM-DD HH:mm:ss，UTC+8
	MinPrice   *common.Decimal `json:"minPrice"` // 最低票价，单位为元
	MaxPrice   *common.Decimal `json:"maxPrice"` // 可见票档最高价，单位为元
	HasRemain  bool            `json:"hasRemain"`
	DeepLink   string          `json:"deepLink"`
}
