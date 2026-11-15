package enum

// Slot 槽位：全部 9 个 SlotKey，appliedSpec 与 droppedConstraints 可用全部取值；
// forget_preference 只接受带 Prefer/Avoid 后缀的 6 个记忆槽位，其余值返回 7007
type Slot string

const (
	SlotCity         Slot = "city"          // 城市
	SlotGenrePrefer  Slot = "genre_prefer"  // 偏好类型
	SlotGenreAvoid   Slot = "genre_avoid"   // 排除类型
	SlotArtistPrefer Slot = "artist_prefer" // 偏好艺人
	SlotArtistAvoid  Slot = "artist_avoid"  // 排除艺人
	SlotVenuePrefer  Slot = "venue_prefer"  // 偏好场馆
	SlotVenueAvoid   Slot = "venue_avoid"   // 排除场馆
	SlotBudgetMax    Slot = "budget_max"    // 价格上限
	SlotTimePref     Slot = "time_pref"     // 时间偏好
)

// IsMemorySlot 判断槽位是否为可写入或删除记忆偏好的记忆槽位
func (s Slot) IsMemorySlot() bool {
	switch s {
	case SlotGenrePrefer, SlotGenreAvoid, SlotArtistPrefer, SlotArtistAvoid, SlotVenuePrefer, SlotVenueAvoid:
		return true
	default:
		return false
	}
}

// Schema 返回记忆槽位所属槽位族；城市、时间窗与预算等非记忆槽位返回 false
func (s Slot) Schema() (PreferenceSchema, bool) {
	switch s {
	case SlotGenrePrefer, SlotGenreAvoid:
		return PreferenceSchemaGenre, true
	case SlotVenuePrefer, SlotVenueAvoid:
		return PreferenceSchemaVenue, true
	case SlotArtistPrefer, SlotArtistAvoid:
		return PreferenceSchemaArtist, true
	default:
		return "", false
	}
}

// TagKind 返回记忆槽位对应的标签维度；非记忆槽位返回 false
func (s Slot) TagKind() (TagKind, bool) {
	schema, ok := s.Schema()
	if !ok {
		return "", false
	}
	return schema.TagKind()
}

// Polarity 返回记忆槽位对应的偏好极性；非记忆槽位返回 false
func (s Slot) Polarity() (PreferencePolarity, bool) {
	switch s {
	case SlotGenrePrefer, SlotVenuePrefer, SlotArtistPrefer:
		return PreferencePolarityPrefer, true
	case SlotGenreAvoid, SlotVenueAvoid, SlotArtistAvoid:
		return PreferencePolarityAvoid, true
	default:
		return "", false
	}
}
