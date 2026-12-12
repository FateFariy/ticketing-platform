package vo

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// RankReason 单条节目的排序解释，与节目卡同序；数值字段在 JSON 边界输出十进制字符串
type RankReason struct {
	ProgramId    int64          `json:"programId,string"` // 节目 ID
	Relevance    common.Decimal `json:"relevance"`        // 相关性
	Favorite     common.Decimal `json:"favorite"`         // 收藏命中
	History      common.Decimal `json:"history"`          // 历史偏好
	Preference   common.Decimal `json:"preference"`       // 抽取偏好
	Availability common.Decimal `json:"availability"`     // 可售性
	OnSale       common.Decimal `json:"onSale"`           // 开售时效
	Repeat       int32          `json:"repeat"`           // 重复超出条数，未扣为 0
	Score        common.Decimal `json:"score"`            // 归一化后的最终得分
}

// ToRecommendSignals 单条排序解释投影为推荐理由标签，始终返回非 nil 切片；四路可用信号任一命中即生成标签
func (r *RankReason) ToRecommendSignals() []enum.RecommendSignal {
	recommends := make([]enum.RecommendSignal, 0, 4)
	if r.Relevance.Sign() > 0 {
		recommends = append(recommends, enum.RecommendSignalRelevance)
	}
	if r.Favorite.Sign() > 0 {
		recommends = append(recommends, enum.RecommendSignalFavorite)
	}
	if r.History.Sign() > 0 {
		recommends = append(recommends, enum.RecommendSignalHistory)
	}
	if r.Preference.Sign() > 0 {
		recommends = append(recommends, enum.RecommendSignalPreference)
	}
	return recommends
}
