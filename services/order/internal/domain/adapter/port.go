package adapter

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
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
	Push(ctx context.Context, messageType enum.MsgType, messageId string, payload any, delay time.Duration) error
}

// ProgramQueryClient 节目查询端口，下单前读取限购阈值
type ProgramQueryClient interface {
	// LimitPerUser 读取节目级限购阈值，小于等于 0 表示不限购
	LimitPerUser(ctx context.Context, programId int64) (int64, error)
}

// PayClient 支付出站端口，发起支付、关闭支付单与退款
type PayClient interface {
	// InitiatePay 发起支付，返回支付链接
	InitiatePay(ctx context.Context, orderNo int64, amount common.Decimal, channel string) (string, error)

	// CancelPay 关闭订单对应的支付单，订单已取消时按幂等处理
	CancelPay(ctx context.Context, orderNo int64, channel string) error

	// RefundPay 对订单发起全额退款，重复退款由下游按订单号幂等处理
	RefundPay(ctx context.Context, orderNo int64, amount common.Decimal, channel string) error
}

// IdempotencyGuard 短窗口幂等守卫端口
type IdempotencyGuard interface {
	// TryAcquire 短窗口幂等守卫：
	//
	//	acquired=true: 本次占位成功，compute 已执行，result 已被闭包赋值并持久化
	//	acquired=false, err=nil: 命中幂等，result 已从 Redis 反序列化写入
	//	acquired=false, err!=nil: 首次请求仍在处理中（返回 common.ErrConcurrent）
	//	acquired=true, err!=nil: compute 业务失败，Redis 占位已清除
	//
	// result 必须是指针（&int64 / &struct / &map），实现层用 json.Marshal/Unmarshal 编解码，
	// 类型安全由调用方传入的指针类型保证。
	TryAcquire(ctx context.Context, key string, ttl time.Duration,
		result any, compute func() error) (acquired bool, err error)
}
