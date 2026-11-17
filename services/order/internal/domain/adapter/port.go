package adapter

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// SeatInventoryClient 库存端口，订单号同时作为库存操作幂等标识
type SeatInventoryClient interface {
	// LockSeats 锁定指定座位或自动连座，返回已锁座位与单价
	LockSeats(ctx context.Context, sel *vo.SeatSelection) ([]*vo.LockedSeat, error)

	// ReleaseSeats 取消订单时释放座位，重复操作由下游按订单号幂等处理
	ReleaseSeats(ctx context.Context, order *aggregate.OrderDetail) error

	// ConfirmSeats 支付成功时确认座位，重复操作由下游按订单号幂等处理
	ConfirmSeats(ctx context.Context, order *aggregate.OrderDetail) error

	// ReclaimSeats 退款成功后回补已售座位，重复回补由下游幂等处理
	ReclaimSeats(ctx context.Context, order *aggregate.OrderDetail) error
}

// OrderLock 一次成功加锁的持有凭证，释放时无需再关心 key 与内部归属值
type OrderLock interface {
	// Unlock 释放本次持有的锁；锁已过期或已被他人持有时静默跳过
	Unlock(ctx context.Context) error
}

// OrderLocker 下单策略维度的分布式锁端口
type OrderLocker interface {
	// TryLock 非阻塞抢锁，未抢到返回 ok=false 且 error 为 nil；ttl 到点自动释放
	TryLock(ctx context.Context, key string, ttl time.Duration) (OrderLock, bool, error)
}

// DelayQueue 本地消息投递端口
type DelayQueue interface {
	// Push 投递本地消息，payload 由实现序列化，同一 messageId 重复投递幂等
	Push(ctx context.Context, messageType int8, messageId string, payload any, delay time.Duration) error
}

// ProgramQueryClient 节目查询端口，下单前读取限购阈值
type ProgramQueryClient interface {
	// LimitPerUser 读取节目级限购阈值，小于等于 0 表示不限购
	LimitPerUser(ctx context.Context, programId int64) (int64, error)
}

// PayClient 支付出站端口，发起支付、关闭支付单与退款
type PayClient interface {
	// InitiatePay 发起支付，返回支付链接
	InitiatePay(ctx context.Context, orderNo int64, amount, channel string) (string, error)

	// CancelPay 关闭订单对应的支付单，订单已取消时按幂等处理
	CancelPay(ctx context.Context, orderNo int64, channel string) error

	// RefundPay 对订单发起全额退款，重复退款由下游按订单号幂等处理
	RefundPay(ctx context.Context, orderNo int64, amount, channel string) error
}

// IdempotencyGuard 创建订单短窗口幂等守卫端口
type IdempotencyGuard interface {
	// Acquire 原子占位，窗口内首次请求返回 true
	Acquire(ctx context.Context, key string, ttl time.Duration) (bool, error)

	// Save 写回已生成的订单号，供窗口内重复请求复用
	Save(ctx context.Context, key string, orderNo int64, ttl time.Duration) error

	// Load 读取窗口内已生成的订单号，返回 0 表示尚未生成或首次请求仍在处理
	Load(ctx context.Context, key string) (int64, error)
}
