package enum

// PreferenceSchema 记忆槽位族：类型、场馆、艺人
type PreferenceSchema string

const (
	PreferenceSchemaGenre  PreferenceSchema = "genre"  // 类型槽位族
	PreferenceSchemaVenue  PreferenceSchema = "venue"  // 场馆槽位族
	PreferenceSchemaArtist PreferenceSchema = "artist" // 艺人槽位族
)

// Slots 返回槽位族对应的正向与负向记忆槽位
func (s PreferenceSchema) Slots() (prefer, avoid Slot) {
	switch s {
	case PreferenceSchemaGenre:
		return SlotGenrePrefer, SlotGenreAvoid
	case PreferenceSchemaVenue:
		return SlotVenuePrefer, SlotVenueAvoid
	case PreferenceSchemaArtist:
		return SlotArtistPrefer, SlotArtistAvoid
	default:
		return "", ""
	}
}

// Slot 把槽位族与记忆极性还原为记忆槽位
func (s PreferenceSchema) Slot(p PreferencePolarity) Slot {
	prefer, avoid := s.Slots()
	if prefer == "" {
		return ""
	}
	switch p {
	case PreferencePolarityPrefer:
		return prefer
	case PreferencePolarityAvoid:
		return avoid
	default:
		return ""
	}
}

// TagKind 把记忆槽位族映射为检索标签维度
func (s PreferenceSchema) TagKind() TagKind {
	switch s {
	case PreferenceSchemaGenre:
		return TagKindGenre
	case PreferenceSchemaVenue:
		return TagKindVenue
	case PreferenceSchemaArtist:
		return TagKindArtist
	default:
		return ""
	}
}
