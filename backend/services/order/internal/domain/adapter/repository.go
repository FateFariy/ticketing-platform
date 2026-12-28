// Package adapter 声明 order 域依赖的仓储端口，实现落在 infrastructure/persistence
package adapter

import (
	"context"
	"time"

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

	// CountOrders 按与列表一致的状态过滤统计订单总数，status < 0 不过滤状态
	CountOrders(ctx context.Context, userId int64, status int32) (int64, error)

	// UpdateOrder 按订单号通用更新订单头，只写入 order 中的非零字段
	UpdateOrder(ctx context.Context, orderNo int64, order *entity.Order) error

	// UpdateOrderStatus 条件更新订单头状态：仅当前状态等于 expect 时写入 target，返回受影响行数
	UpdateOrderStatus(ctx context.Context, orderNo int64, expect, target enum.OrderStatus) (int64, error)

	// ListActiveTicketCounts 查询用户在同一节目下未取消、未退款订单的票数，键为订单号，值为票数，供计数重建
	ListActiveTicketCounts(ctx context.Context, userId, programId int64) (map[int64]int64, error)
}

// OutboxRepository 本地消息 outbox 端口，一次投递生命周期内的读写均在此声明
type OutboxRepository interface {
	// InsertMessage 按 message_id 幂等写入消息，已存在时不覆盖
	InsertMessage(ctx context.Context, message *entity.OutboxMessage) error

	// SelectMessageByMessageId 按 message_id 查询消息，不存在返回 ErrMessageNotFound
	SelectMessageByMessageId(ctx context.Context, messageId string) (*entity.OutboxMessage, error)

	// ListDueMessages 扫描到期可投递消息：待投递或失败、重试次数未达上限、next_retry_at 为空或不晚于 now
	ListDueMessages(ctx context.Context, now time.Time, maxRetry int8, limit int) ([]*entity.OutboxMessage, error)

	// UpdateMessageClaim 条件抢占：待投递或失败置为已分发，返回受影响行数，0 表示被其他实例抢占
	UpdateMessageClaim(ctx context.Context, messageId string) (int64, error)

	// UpdateMessageConsumed 投递成功置为已消费
	UpdateMessageConsumed(ctx context.Context, messageId string) error

	// UpdateMessageFailed 投递失败置为失败并记录重试次数与下次重试时间
	UpdateMessageFailed(ctx context.Context, messageId string, retryCount int8, nextRetryAt time.Time) error

	// UpdateMessageReclaimed 把超过租约仍未推进的消息重置为失败，返回回收行数
	UpdateMessageReclaimed(ctx context.Context, deadline, nextRetryAt time.Time) (int64, error)

	// UpdateMessageSuperseded 仅在消息仍为待投递时将其置为已消费，作为创建事务与中继的互斥令牌；
	// 返回受影响行数，0 表示消息已被中继抢占或已进入其他终态
	UpdateMessageSuperseded(ctx context.Context, messageId string) (int64, error)

	// UpdateMessagePayload 仅在消息仍为待投递时更新 payload 与 next_retry_at，返回受影响行数，0 表示已被抢占或进入其他状态
	UpdateMessagePayload(ctx context.Context, messageId string, payload []byte, nextRetryAt *time.Time) (int64, error)
}
