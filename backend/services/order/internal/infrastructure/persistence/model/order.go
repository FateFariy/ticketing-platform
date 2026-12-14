// Package model 定义 order 服务的 GORM 行模型，一表一文件
package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Order order 表行模型
type Order struct {
	common.Model
	OrderNo                 int64          `gorm:"column:order_no;type:bigint"`
	UserId                  int64          `gorm:"column:user_id;type:bigint"`
	ProgramId               int64          `gorm:"column:program_id;type:bigint"`
	ProgramTicketCategoryId int64          `gorm:"column:program_ticket_category_id;type:bigint"`
	TicketCount             int32          `gorm:"column:ticket_count;type:int"`
	OrderPrice              common.Decimal `gorm:"column:order_price;type:decimal(10,2)"`
	PayChannel              string         `gorm:"column:pay_channel;type:varchar(32)"`
	OrderStatus             int8           `gorm:"column:order_status;type:tinyint"`
	PayDeadline             time.Time      `gorm:"column:pay_deadline;type:datetime"`
}
