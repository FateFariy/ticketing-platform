// Package aggregate 定义订单聚合
package aggregate

import "github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"

// OrderDetail 订单聚合根
type OrderDetail struct {
	Order   *entity.Order         // 订单头
	Tickets []*entity.OrderTicket // 座位明细
}
