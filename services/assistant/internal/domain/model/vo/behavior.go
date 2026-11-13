package vo

// FavoriteSignals 收藏信号：收藏节目补齐后的艺人、类型与节目 ID
type FavoriteSignals struct {
	ProgramIds []int64  `json:"programIds"` // 收藏节目 ID
	Artists    []string `json:"artists"`    // 收藏节目艺人
	Genres     []string `json:"genres"`     // 收藏节目类型
}

// WatchSignals 观看历史信号：看过的节目补齐后的艺人、类型与节目 ID
type WatchSignals struct {
	ProgramIds []int64  `json:"programIds"` // 看过的节目 ID
	Artists    []string `json:"artists"`    // 看过的节目艺人
	Genres     []string `json:"genres"`     // 看过的节目类型
}

// BehaviorSignals 本轮行为信号：nil 表示该路来源不可用，非 nil 表示可用（可能为空清单）
type BehaviorSignals struct {
	Favorite *FavoriteSignals `json:"favorite,omitempty"` // 收藏信号
	Watch    *WatchSignals    `json:"watch,omitempty"`    // 观看历史信号
}
