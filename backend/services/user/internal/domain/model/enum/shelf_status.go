// Package enum 定义 user 域的枚举类型
package enum

// ShelfStatus 收藏条目对应的节目状态：在售、已下架、已失效
type ShelfStatus int32

const (
	ShelfStatusOnSale   ShelfStatus = 1 // 在售
	ShelfStatusOffShelf ShelfStatus = 2 // 已下架
	ShelfStatusInvalid  ShelfStatus = 3 // 已失效
)
