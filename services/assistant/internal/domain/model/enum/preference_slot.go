package enum

// PreferenceSchema 记忆槽位族：类型、场馆、艺人
type PreferenceSchema string

const (
	PreferenceSchemaGenre  PreferenceSchema = "genre"  // 类型槽位族
	PreferenceSchemaVenue  PreferenceSchema = "venue"  // 场馆槽位族
	PreferenceSchemaArtist PreferenceSchema = "artist" // 艺人槽位族
)

// Slots 返回槽位族对应的正向与负向记忆槽位
func (s PreferenceSchema) Slots() (prefer, avoid Slot, ok bool) {
	switch s {
	case PreferenceSchemaGenre:
		return SlotGenrePrefer, SlotGenreAvoid, true
	case PreferenceSchemaVenue:
		return SlotVenuePrefer, SlotVenueAvoid, true
	case PreferenceSchemaArtist:
		return SlotArtistPrefer, SlotArtistAvoid, true
	default:
		return "", "", false
	}
}

// Slot 把槽位族与记忆极性还原为记忆槽位
func (s PreferenceSchema) Slot(p PreferencePolarity) (Slot, bool) {
	prefer, avoid, ok := s.Slots()
	if !ok {
		return "", false
	}
	switch p {
	case PreferencePolarityPrefer:
		return prefer, true
	case PreferencePolarityAvoid:
		return avoid, true
	default:
		return "", false
	}
}

// TagKind 把记忆槽位族映射为检索标签维度
func (s PreferenceSchema) TagKind() (TagKind, bool) {
	switch s {
	case PreferenceSchemaGenre:
		return TagKindGenre, true
	case PreferenceSchemaVenue:
		return TagKindVenue, true
	case PreferenceSchemaArtist:
		return TagKindArtist, true
	default:
		return "", false
	}
}

// IsValid 判断极性是否属于记忆极性
func (p PreferencePolarity) IsValid() bool {
	switch p {
	case PreferencePolarityPrefer, PreferencePolarityAvoid:
		return true
	default:
		return false
	}
}
