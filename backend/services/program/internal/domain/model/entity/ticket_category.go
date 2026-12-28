package entity

import "github.com/swiftbit/ticketing-platform/pkg/common"

// TicketCategory 票档实体
type TicketCategory struct {
	ID         int64          `gorm:"column:id"`           // 票档 ID
	ProgramId  int64          `gorm:"column:program_id"`   // 节目 ID
	ShowTimeId int64          `gorm:"column:show_time_id"` // 所属场次 ID
	Name       string         `gorm:"column:name"`         // 票档名
	Price      common.Decimal `gorm:"column:price;"`       // 单价（元）
	Total      int64          `gorm:"column:total"`        // 总票数
}
