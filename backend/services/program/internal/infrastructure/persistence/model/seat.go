package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// Seat seat 表行模型
type Seat struct {
	common.Model
	ProgramId        int64 `gorm:"column:program_id;type:bigint"`         // 节目 ID
	TicketCategoryId int64 `gorm:"column:ticket_category_id;type:bigint"` // 票档 ID
	RowNo            int32 `gorm:"column:row_no;type:int"`                // 排号
	ColNo            int32 `gorm:"column:col_no;type:int"`                // 列号
}
