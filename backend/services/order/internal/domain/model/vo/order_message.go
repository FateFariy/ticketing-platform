package vo

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// CreateOrderPayload 创建订单消息 payload
type CreateOrderPayload struct {
	OrderNo          int64          `json:"orderNo"`          // 订单号
	UserId           int64          `json:"userId"`           // 用户 ID
	ProgramId        int64          `json:"programId"`        // 节目 ID
	TicketCategoryId int64          `json:"ticketCategoryId"` // 票档 ID
	Count            int64          `json:"count"`            // 购买数量
	Price            common.Decimal `json:"price"`            // 座位单价（元）
}
