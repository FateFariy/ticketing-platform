package vo

import "github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/enum"

// WishlistItem 收藏条目值对象：收藏关系 + 节目摘要 + 节目状态
type WishlistItem struct {
	ProgramId   int64            // 节目 ID
	ShelfStatus enum.ShelfStatus // 节目状态：1 在售 2 已下架 3 已失效
	Title       string           // 节目标题
	ImageUrl    string           // 节目海报地址
	City        string           // 城市
	Venue       string           // 场馆
	ShowTime    string           // 最近一场演出时间（UTC+8 字符串）
	MinPrice    string           // 最低价
	Genres      []string         // 节目类型
}
