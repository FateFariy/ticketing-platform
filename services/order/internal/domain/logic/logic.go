package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// TicketOrderLogic 订单领域用例
type TicketOrderLogic interface {
	// CreateOrder 按幂等与策略执行创建 Saga
	CreateOrder(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error)

	// GetOrder 按订单号查询并校验归属，不存在或不归属返回 4001
	GetOrder(ctx context.Context, orderNo, userId int64) (*aggregate.OrderDetail, error)

	// ListOrders 归一化分页后按用户倒序查询订单
	ListOrders(ctx context.Context, userId int64, status, page, pageSize int32) ([]*entity.Order, error)

	// PayOrder 调 pay 发起支付并返回支付链接，本步骤不流转订单状态
	PayOrder(ctx context.Context, orderNo int64) (string, error)

	// CancelOrder 待支付订单取消并释放座位，重复取消幂等
	CancelOrder(ctx context.Context, orderNo int64) error

	// PayNotify 支付回调幂等推进，已取消迟到回调进入自动退款
	PayNotify(ctx context.Context, orderNo int64) error
}
