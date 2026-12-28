// Package enum 定义订单状态枚举与合法迁移表
package enum

import "slices"

// OrderStatus 订单状态
type OrderStatus int8

const (
	OrderStatusNoPay     OrderStatus = 0 // 待支付
	OrderStatusPayed     OrderStatus = 1 // 已支付
	OrderStatusCancelled OrderStatus = 2 // 已取消
	OrderStatusRefunded  OrderStatus = 3 // 已退款
)

var orderTransitions = map[OrderStatus][]OrderStatus{
	OrderStatusNoPay:     {OrderStatusPayed, OrderStatusCancelled},
	OrderStatusPayed:     {OrderStatusRefunded},
	OrderStatusCancelled: {OrderStatusRefunded},
	OrderStatusRefunded:  {},
}

// CanTransit 判断 from → to 是否为合法迁移
func (from OrderStatus) CanTransit(to OrderStatus) bool {
	return slices.Contains(orderTransitions[from], to)
}
