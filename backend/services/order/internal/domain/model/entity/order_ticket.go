// Package entity 定义订单领域实体
package entity

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// OrderTicket 订单座位明细实体
type OrderTicket struct {
	ID               int64            `gorm:"column:id"`
	OrderNo          int64            `gorm:"column:order_no"`
	UserId           int64            `gorm:"column:user_id"`
	ProgramId        int64            `gorm:"column:program_id"`
	TicketCategoryId int64            `gorm:"column:ticket_category_id"`
	SeatId           int64            `gorm:"column:seat_id"`
	RowNo            int32            `gorm:"column:seat_row"`
	ColNo            int32            `gorm:"column:seat_col"`
	Price            common.Decimal   `gorm:"column:price"`
	OrderStatus      enum.OrderStatus `gorm:"column:order_status"`
}
