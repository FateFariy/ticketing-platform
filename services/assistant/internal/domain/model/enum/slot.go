package enum

// Slot 槽位：全部 10 个 SlotKey，Question 与 missingSlots 可用全部取值；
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
	SlotQuantity     Slot = "quantity"      // 购票张数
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
