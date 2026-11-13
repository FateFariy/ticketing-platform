package vo

import "github.com/swiftbit/ticketing-platform/pkg/common"

// RankReason 单条节目的排序解释，与节目卡同序；数值字段在 JSON 边界输出十进制字符串
type RankReason struct {
	ProgramId    int64          `json:"programId"`    // 节目 ID
	Relevance    common.Decimal `json:"relevance"`    // 相关性
	Favorite     common.Decimal `json:"favorite"`     // 收藏命中
	History      common.Decimal `json:"history"`      // 历史偏好
	Preference   common.Decimal `json:"preference"`   // 抽取偏好
	Availability common.Decimal `json:"availability"` // 可售性
	OnSale       common.Decimal `json:"onSale"`       // 开售时效
	Repeat       int32          `json:"repeat"`       // 重复超出条数，未扣为 0
	Score        common.Decimal `json:"score"`        // 归一化后的最终得分
}
