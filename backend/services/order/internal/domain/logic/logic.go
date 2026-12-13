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

	// ListOrders 按用户倒序查询订单
	ListOrders(ctx context.Context, userId int64, status, page, pageSize int32) ([]*entity.Order, error)

	// ListOrderViews 查询订单列表视图，回填节目展示字段与总数；节目查询失败时整体报错
	ListOrderViews(ctx context.Context, userId int64, status, page, pageSize int32) ([]*aggregate.OrderListItem, int64, error)

	// PayOrder 调 pay 发起支付并返回支付链接：先校验订单归属，成功后覆盖持久化渠道，本步骤不流转订单状态
	PayOrder(ctx context.Context, orderNo, userId int64, channel string) (string, error)

	// PayNotify 支付回调幂等推进，已取消迟到回调进入自动退款
	PayNotify(ctx context.Context, orderNo int64) error

	// CancelOrder 系统内部取消路径：按订单号取消并释放座位，重复取消幂等，不做归属校验
	CancelOrder(ctx context.Context, orderNo int64) error

	// CancelOrderByUser 用户取消路径：先校验订单归属，不属于当前用户返回 4001，其余与 CancelOrder 一致
	CancelOrderByUser(ctx context.Context, orderNo, userId int64) error

	// RefundOrder 主动退款：仅本人已支付订单可退，退款成功后流转为已退款，不回补座位
	RefundOrder(ctx context.Context, orderNo, userId int64) error
}
