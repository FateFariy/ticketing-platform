// Package aggregate 定义订单聚合
package aggregate

import (
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// OrderDetail 订单聚合根
type OrderDetail struct {
	Order   *entity.Order         // 订单头
	Tickets []*entity.OrderTicket // 座位明细
	Program *vo.ProgramBrief      // 节目展示摘要，读模型查询结果，写路径为 nil
}

// OrderListItem 订单列表条目领域视图：订单头与节目展示摘要
type OrderListItem struct {
	Order   *entity.Order    // 订单头
	Program *vo.ProgramBrief // 节目展示摘要，未命中时为零值视图
}

// OrderEventSeatPayload 从订单聚合固化领域事件中的座位 payload
func (d *OrderDetail) OrderEventSeatPayload() *vo.OrderEventSeatPayload {
	return &vo.OrderEventSeatPayload{
		OrderNo:          d.Order.OrderNo,
		UserId:           d.Order.UserId,
		ProgramId:        d.Order.ProgramId,
		TicketCategoryId: d.Order.TicketCategoryId,
		SeatIds:          utils.Map(d.Tickets, func(t *entity.OrderTicket) int64 { return t.SeatId }),
		Count:            int64(d.Order.TicketCount),
	}
}
