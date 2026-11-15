package vo

import "github.com/swiftbit/ticketing-platform/pkg/utils"

// FavoriteSignals 收藏信号：收藏节目补齐后的艺人、类型与节目 ID
type FavoriteSignals struct {
	ProgramIds []int64  `json:"programIds"` // 收藏节目 ID
	Artists    []string `json:"artists"`    // 收藏节目艺人
	Genres     []string `json:"genres"`     // 收藏节目类型
}

// Ids 取节目 ID；信号不可用返回 nil
func (s *FavoriteSignals) Ids() []int64 {
	if s == nil {
		return nil
	}
	return s.ProgramIds
}

// Empty 判断收藏信号清单是否为空；信号不可用视为空
func (s *FavoriteSignals) Empty() bool {
	return s == nil || (len(s.ProgramIds) == 0 && len(s.Artists) == 0 && len(s.Genres) == 0)
}

// Reduce 按补齐后的节目归约收藏信号的艺人、类型与节目 ID；可用但无命中时返回空结构
func (s *FavoriteSignals) Reduce(byId map[int64]*ProgramHit) *FavoriteSignals {
	if s == nil {
		return nil
	}
	reduced := &FavoriteSignals{ProgramIds: []int64{}, Artists: []string{}, Genres: []string{}}
	for _, programId := range utils.Distinct(s.ProgramIds, func(id int64) int64 { return id }) {
		if hit, ok := byId[programId]; ok {
			reduced.ProgramIds = append(reduced.ProgramIds, programId)
			reduced.Artists = append(reduced.Artists, hit.Artists...)
			reduced.Genres = append(reduced.Genres, hit.Genres...)
		}
	}
	reduced.Artists = utils.Distinct(reduced.Artists, func(value string) string { return value })
	reduced.Genres = utils.Distinct(reduced.Genres, func(value string) string { return value })
	return reduced
}

// WatchSignals 观看历史信号：看过的节目补齐后的艺人、类型与节目 ID
type WatchSignals struct {
	ProgramIds []int64  `json:"programIds"` // 看过的节目 ID
	Artists    []string `json:"artists"`    // 看过的节目艺人
	Genres     []string `json:"genres"`     // 看过的节目类型
}

// Ids 取节目 ID；信号不可用返回 nil
func (s *WatchSignals) Ids() []int64 {
	if s == nil {
		return nil
	}
	return s.ProgramIds
}

// Empty 判断观看历史信号清单是否为空；信号不可用视为空
func (s *WatchSignals) Empty() bool {
	return s == nil || (len(s.ProgramIds) == 0 && len(s.Artists) == 0 && len(s.Genres) == 0)
}

// Reduce 按补齐后的节目归约观看历史信号的艺人、类型与节目 ID；可用但无命中时返回空结构
func (s *WatchSignals) Reduce(byId map[int64]*ProgramHit) *WatchSignals {
	if s == nil {
		return nil
	}
	reduced := &WatchSignals{ProgramIds: []int64{}, Artists: []string{}, Genres: []string{}}
	for _, programId := range utils.Distinct(s.ProgramIds, func(id int64) int64 { return id }) {
		if hit, ok := byId[programId]; ok {
			reduced.ProgramIds = append(reduced.ProgramIds, programId)
			reduced.Artists = append(reduced.Artists, hit.Artists...)
			reduced.Genres = append(reduced.Genres, hit.Genres...)
		}
	}
	reduced.Artists = utils.Distinct(reduced.Artists, func(value string) string { return value })
	reduced.Genres = utils.Distinct(reduced.Genres, func(value string) string { return value })
	return reduced
}
