package search

import (
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// RecommendReason 单条节目的推荐理由标签，与节目卡同序；signals 为空数组表示无偏好证据
type RecommendReason struct {
	ProgramId int64                  `json:"programId"` // 节目 ID
	Signals   []enum.RecommendSignal `json:"signals"`   // 命中的推荐理由标签
}

// ToRecommendation 单条排序解释投影为推荐理由标签；四路可用信号任一命中即生成标签
func ToRecommendation(r *vo.RankReason) *RecommendReason {
	signals := make([]enum.RecommendSignal, 0, 4)
	if r.Relevance.Sign() > 0 {
		signals = append(signals, enum.RecommendSignalRelevance)
	}
	if r.Favorite.Sign() > 0 {
		signals = append(signals, enum.RecommendSignalFavorite)
	}
	if r.History.Sign() > 0 {
		signals = append(signals, enum.RecommendSignalHistory)
	}
	if r.Preference.Sign() > 0 {
		signals = append(signals, enum.RecommendSignalPreference)
	}
	return &RecommendReason{ProgramId: r.ProgramId, Signals: signals}
}
