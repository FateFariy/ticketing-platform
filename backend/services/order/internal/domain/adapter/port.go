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
	// LockSeats 锁定指定座位或随机分配，返回已锁座位与单价
	LockSeats(ctx context.Context, sel *vo.SeatSelection) ([]*vo.LockedSeat, error)

	// ReleaseSeats 取消订单时释放座位，重复操作由下游按订单号幂等处理
	ReleaseSeats(ctx context.Context, order *aggregate.OrderDetail) error

	// ConfirmSeats 支付成功时确认座位，重复操作由下游按订单号幂等处理
	ConfirmSeats(ctx context.Context, order *aggregate.OrderDetail) error

	// ReclaimSeats 退款成功后回补已售座位，重复回补由下游幂等处理
	ReclaimSeats(ctx context.Context, order *aggregate.OrderDetail) error
}

// ProgramQueryClient 节目查询端口，下单前读取限购阈值，中继回查创建结果
type ProgramQueryClient interface {
	// LimitPerUser 读取节目级限购阈值，小于等于 0 表示不限购
	LimitPerUser(ctx context.Context, programId int64) (int64, error)

	// GetLockResult 回查锁座结果三态；ticketCategoryId 用于定位订单座位索引，locked 时返回座位明细
	GetLockResult(ctx context.Context, programId, orderNo, ticketCategoryId int64) (enum.LockResultState, []*vo.LockedSeat, error)

	// ListPrograms 按 ID 批量取节目展示摘要，返回顺序与入参一致，未命中项不返回
	ListPrograms(ctx context.Context, programIds []int64) ([]*vo.ProgramBrief, error)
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

// LimitCounter 用户节目维度的限购票数计数端口，以订单号加序号的成员表示占用票数
type LimitCounter interface {
	// TryReserve 在阈值内累加本次票数：按 orderNo:0..count-1 写入成员，超限则回滚同一批成员；
	// limit<=0 时直接返回 true 且不写存储；重复同一订单号累加不改变计数
	TryReserve(ctx context.Context, userId, programId, orderNo, count, limit int64) (bool, error)

	// Release 按订单号与票数移除成员，重复移除无副作用
	Release(ctx context.Context, userId, programId, orderNo, count int64) error

	// Rebuild 用给定订单票数替换用户节目维度的全部成员，重复执行结果一致
	Rebuild(ctx context.Context, userId, programId int64, counts map[int64]int64) error
}
