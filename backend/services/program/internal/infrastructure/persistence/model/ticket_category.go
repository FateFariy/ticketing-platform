package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// TicketCategory ticket_category 表行模型
type TicketCategory struct {
	common.Model
	ProgramId  int64          `gorm:"column:program_id;type:bigint"`   // 节目 ID
	ShowTimeId int64          `gorm:"column:show_time_id;type:bigint"` // 所属场次 ID
	Name       string         `gorm:"column:name;type:varchar(64)"`    // 票档名
	Price      common.Decimal `gorm:"column:price;type:decimal(10,2)"` // 单价（元）
	Total      int64          `gorm:"column:total;type:int"`           // 总票数
}
