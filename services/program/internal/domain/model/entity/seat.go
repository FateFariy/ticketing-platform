package entity

// Seat 座位静态属性实体
type Seat struct {
	ID               int64 `gorm:"column:id"`                 // 座位 ID
	ProgramId        int64 `gorm:"column:program_id"`         // 节目 ID
	TicketCategoryId int64 `gorm:"column:ticket_category_id"` // 票档 ID
	RowNo            int32 `gorm:"column:row_no"`             // 排号
	ColNo            int32 `gorm:"column:col_no"`             // 列号
}
