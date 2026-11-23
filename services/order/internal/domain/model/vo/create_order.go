package vo

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// CreateOrderPayload 创建订单消息 payload，分 pending 与 ready 两阶段
type CreateOrderPayload struct {
	Stage            enum.CreateOrderStage `json:"stage"`            // 消息阶段
	OrderNo          int64                 `json:"orderNo"`          // 订单号
	UserId           int64                 `json:"userId"`           // 用户 ID
	ProgramId        int64                 `json:"programId"`        // 节目 ID
	TicketCategoryId int64                 `json:"ticketCategoryId"` // 票档 ID
	Count            int64                 `json:"count"`            // 购买数量
	Price            common.Decimal        `json:"price"`            // 座位单价（元）
	DueAt            *time.Time            `json:"dueAt,omitempty"`  // 业务截止时间，ready 阶段写入
	Seats            []*LockedSeat         `json:"seats,omitempty"`  // 锁座成功后的座位明细
}
