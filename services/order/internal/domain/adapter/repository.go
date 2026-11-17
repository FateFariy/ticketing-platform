// Package adapter 声明 order 域依赖的仓储端口，实现落在 infrastructure/persistence
package adapter

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// TicketOrderRepository 订单仓储端口
type TicketOrderRepository interface {
	// Do 在单库事务内执行 fn，只有回调内的仓储调用参与事务
	Do(ctx context.Context, fn func(ctx context.Context) error) error

	// InsertOrder 写入订单头
	InsertOrder(ctx context.Context, order *entity.Order) error

	// InsertOrderTickets 批量写入座位明细，空列表直接返回
	InsertOrderTickets(ctx context.Context, tickets []*entity.OrderTicket) error

	// SelectOrderByNo 按订单号取订单头，不存在返回 ErrOrderNotFound
	SelectOrderByNo(ctx context.Context, orderNo int64) (*entity.Order, error)

	// ListOrderTickets 按订单号取座位明细，按 ID 升序，无记录返回空切片
	ListOrderTickets(ctx context.Context, orderNo int64) ([]*entity.OrderTicket, error)

	// ListOrders 按用户分页取订单头，status < 0 不过滤状态；offset 翻页，按创建时间倒序
	ListOrders(ctx context.Context, userId int64, status int32, page, pageSize int32) ([]*entity.Order, error)

	// UpdateOrder 按订单号通用更新订单头，只写入 order 中的非零字段
	UpdateOrder(ctx context.Context, orderNo int64, order *entity.Order) error

	// UpdateOrderStatus 条件更新订单头状态：仅当前状态等于 expect 时写入 target，返回受影响行数
	UpdateOrderStatus(ctx context.Context, orderNo int64, expect, target enum.OrderStatus) (int64, error)

	// CountAccountOrders 统计用户在同一节目下未取消、未退款的订单数，供限购判定
	CountAccountOrders(ctx context.Context, userId, programId int64) (int64, error)
}
