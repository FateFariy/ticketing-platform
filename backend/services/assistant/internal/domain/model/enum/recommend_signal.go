package enum

// RecommendSignal 推荐理由标签：模型视图据此转述「为什么推荐」
type RecommendSignal string

const (
	RecommendSignalRelevance  RecommendSignal = "relevance_match"  // 相关性命中
	RecommendSignalFavorite   RecommendSignal = "favorite_match"   // 收藏清单的艺人或类型命中
	RecommendSignalHistory    RecommendSignal = "history_match"    // 观看历史的艺人或类型命中
	RecommendSignalPreference RecommendSignal = "preference_match" // 记忆投影的正向偏好命中
)
