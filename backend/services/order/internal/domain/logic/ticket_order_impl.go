package logic

import (
	"context"
	"errors"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

const statusAll int32 = -1

// errStatusNotApplied 条件更新未命中，用于让事务回滚且不写入重复任务
var errStatusNotApplied = errors.New("订单状态条件更新未命中")

// TicketOrderLogicImpl 订单用例实现，状态写入只经聚合根 TransitTo
type TicketOrderLogicImpl struct {
	repo          adapter.TicketOrderRepository // 订单仓储
	outbox        adapter.OutboxRepository      // outbox 仓储，负责消息落库与状态推进
	inventory     adapter.SeatInventoryClient   // 座位库存端口
	programs      adapter.ProgramQueryClient    // 节目查询端口，读取限购阈值
	pay           adapter.PayClient             // 支付出站端口，发起支付
	idempotency   adapter.IdempotencyGuard      // 创建订单短窗口幂等守卫，支付回调不使用
	limitCounter  adapter.LimitCounter          // 限购票数计数端口
	dispatcher    OutboxDispatcher              // 提交后快路径派发端口，nil 表示关闭
	now           func() time.Time              // 时钟注入
	payTimeout    time.Duration                 // 支付超时
	idempotentTTL time.Duration                 // 下单幂等窗口
}

var _ TicketOrderLogic = (*TicketOrderLogicImpl)(nil)

// NewTicketOrderLogic 构造订单用例
func NewTicketOrderLogic(repo adapter.TicketOrderRepository, outbox adapter.OutboxRepository,
	inventory adapter.SeatInventoryClient, programs adapter.ProgramQueryClient, pay adapter.PayClient,
	idempotency adapter.IdempotencyGuard, limitCounter adapter.LimitCounter, dispatcher OutboxDispatcher,
	now func() time.Time, payTimeout, idempotentTTL time.Duration) *TicketOrderLogicImpl {
	return &TicketOrderLogicImpl{
		repo:          repo,
		outbox:        outbox,
		inventory:     inventory,
		programs:      programs,
		pay:           pay,
		idempotency:   idempotency,
		limitCounter:  limitCounter,
		dispatcher:    dispatcher,
		now:           now,
		payTimeout:    payTimeout,
		idempotentTTL: idempotentTTL,
	}
}

// CreateOrder 下单入口：短窗口幂等守卫包裹创建受理，窗口内同一请求只锁座一次
func (l *TicketOrderLogicImpl) CreateOrder(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	var detail *aggregate.OrderDetail
	var orderNo int64

	_, err := l.idempotency.TryAcquire(ctx, cmd.IdempotencyKey(), l.idempotentTTL,
		&orderNo, func() error {
			d, err := l.create(ctx, cmd)
			if err != nil {
				return err
			}
			detail = d
			orderNo = d.Order.OrderNo
			return nil
		})
	if err != nil {
		return nil, err
	}
	if detail != nil {
		return detail, nil
	}
	// 幂等命中时订单可能尚未落库，返回受理回执而非查库
	return &aggregate.OrderDetail{Order: &entity.Order{
		OrderNo: orderNo,
		UserId:  cmd.UserId,
	}}, nil
}

// create 创建受理：读取阈值 → 累加限购 → 写创建消息 → 锁座 → 返回订单号
func (l *TicketOrderLogicImpl) create(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	limit, err := l.programs.LimitPerUser(ctx, cmd.ProgramId)
	if err != nil {
		return nil, err
	}
	orderNo := utils.GetSnowflakeNextID()
	reserved := false
	if limit > 0 {
		allowed, err := l.limitCounter.TryReserve(ctx, cmd.UserId, cmd.ProgramId, orderNo, cmd.Count, limit)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, errorx.ErrPurchaseLimitExceeded
		}
		reserved = true
	}

	detail, err := l.accept(ctx, cmd, orderNo)
	if err != nil && reserved {
		if releaseErr := l.limitCounter.Release(ctx, cmd.UserId, cmd.ProgramId, orderNo, cmd.Count); releaseErr != nil {
			logx.WithContext(ctx).Errorf("[order] 订单 %d 回滚限购计数失败: %v", orderNo, releaseErr)
		}
	}
	return detail, err
}

// accept 受理创建：写创建消息并锁座，三态定论交由中继回查 program 侧
func (l *TicketOrderLogicImpl) accept(ctx context.Context, cmd *vo.OrderCommand, orderNo int64) (*aggregate.OrderDetail, error) {
	payload := &vo.CreateOrderPayload{
		OrderNo:          orderNo,
		UserId:           cmd.UserId,
		ProgramId:        cmd.ProgramId,
		TicketCategoryId: cmd.TicketCategoryId,
		Count:            cmd.Count,
		Price:            cmd.Price,
	}
	message := entity.NewOrderCreatedMessage(payload)
	if err := l.outbox.InsertMessage(ctx, message); err != nil {
		return nil, err
	}

	_, err := l.inventory.LockSeats(ctx, &vo.SeatSelection{
		OrderNo:          orderNo,
		ProgramId:        cmd.ProgramId,
		TicketCategoryId: cmd.TicketCategoryId,
		Type:             cmd.Type,
		SeatIds:          cmd.SeatIds,
		Count:            cmd.Count,
		Price:            cmd.Price,
		UserId:           cmd.UserId,
	})
	if err != nil {
		// 失败定论由 program 侧写入，消息保留待中继回查
		return nil, err
	}

	return &aggregate.OrderDetail{Order: &entity.Order{
		OrderNo:          orderNo,
		UserId:           cmd.UserId,
		ProgramId:        cmd.ProgramId,
		TicketCategoryId: cmd.TicketCategoryId,
		TicketCount:      int32(cmd.Count),
		OrderStatus:      enum.OrderStatusNoPay,
		OrderPrice:       cmd.Price.Mul(common.NewFromInt(cmd.Count)),
	}}, nil
}

// GetOrder 按订单号查询详情并校验归属，不存在或不归属均返回 4001；节目查询失败时整体报错
func (l *TicketOrderLogicImpl) GetOrder(ctx context.Context, orderNo, userId int64) (*aggregate.OrderDetail, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if order.UserId != userId {
		return nil, errorx.ErrOrderNotFound.Format(orderNo)
	}
	tickets, err := l.repo.ListOrderTickets(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	briefs, err := l.programBriefs(ctx, order.ProgramId)
	if err != nil {
		return nil, err
	}
	return &aggregate.OrderDetail{
		Order:   order,
		Tickets: tickets,
		Program: utils.PointerOrZero(briefs[order.ProgramId]),
	}, nil
}

// ListOrders 按用户倒序查询订单头
func (l *TicketOrderLogicImpl) ListOrders(ctx context.Context, userId int64, status, page, pageSize int32) ([]*entity.Order, error) {
	return l.repo.ListOrders(ctx, userId, max(status, statusAll), page, pageSize)
}

// ListOrderViews 查询订单列表视图：状态过滤与分页不变，按订单原顺序回填节目展示字段并返回总数
func (l *TicketOrderLogicImpl) ListOrderViews(ctx context.Context, userId int64, status, page, pageSize int32) ([]*aggregate.OrderListItem, int64, error) {
	normalized := max(status, statusAll)
	orders, err := l.repo.ListOrders(ctx, userId, normalized, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	total, err := l.repo.CountOrders(ctx, userId, normalized)
	if err != nil {
		return nil, 0, err
	}
	programIds := utils.Map(orders, func(o *entity.Order) int64 { return o.ProgramId })
	briefs, err := l.programBriefs(ctx, programIds...)
	if err != nil {
		return nil, 0, err
	}
	items := utils.Map(orders, func(o *entity.Order) *aggregate.OrderListItem {
		return &aggregate.OrderListItem{Order: o, Program: utils.PointerOrZero(briefs[o.ProgramId])}
	})
	return items, total, nil
}

// programBriefs 去重后一次批量取节目摘要，返回按节目 ID 索引的映射
func (l *TicketOrderLogicImpl) programBriefs(ctx context.Context, programIds ...int64) (map[int64]*vo.ProgramBrief, error) {
	if len(programIds) == 0 {
		return map[int64]*vo.ProgramBrief{}, nil
	}
	briefs, err := l.programs.ListPrograms(ctx, utils.Distinct(programIds))
	if err != nil {
		return nil, err
	}
	return utils.MapBy(briefs, func(b *vo.ProgramBrief) (int64, *vo.ProgramBrief) {
		return b.ProgramId, b
	}), nil
}

// PayOrder 调 pay 发起支付并返回支付链接，先校验归属再持久化渠道后发起支付，本步骤不流转订单状态
func (l *TicketOrderLogicImpl) PayOrder(ctx context.Context, orderNo, userId int64, channel string) (string, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return "", err
	}
	if order.UserId != userId {
		return "", errorx.ErrOrderNotFound.Format(orderNo)
	}
	if order.OrderStatus != enum.OrderStatusNoPay {
		return "", errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
	if err = l.repo.UpdateOrder(ctx, orderNo, &entity.Order{PayChannel: channel}); err != nil {
		return "", err
	}
	return l.pay.InitiatePay(ctx, orderNo, order.OrderPrice, channel)
}

// PayNotify 支付回调：待支付推进为已支付并写入确认任务，已取消迟到回调流转已退款并写入回补与退款任务
func (l *TicketOrderLogicImpl) PayNotify(ctx context.Context, orderNo int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	// 待支付先抢占条件更新；未命中说明并发请求已抢先落库，重读终态后由下方同一张状态矩阵收口
	if detail.Order.OrderStatus == enum.OrderStatusNoPay {
		message := l.eventMessage(detail, enum.EventOrderPaid)
		current, applied, err := l.transitAndEnqueue(ctx, detail, enum.OrderStatusNoPay, enum.OrderStatusPayed, message)
		if err != nil {
			return err
		}
		if applied {
			return nil
		}
		detail.Order = current
	}
	switch detail.Order.OrderStatus {
	case enum.OrderStatusPayed:
		return l.ensureEventMessage(ctx, detail, enum.EventOrderPaid)
	case enum.OrderStatusCancelled:
		return l.doRefund(ctx, detail, enum.OrderStatusCancelled)
	case enum.OrderStatusRefunded:
		return l.ensureEventMessage(ctx, detail, enum.EventOrderRefunded)
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// CancelOrder 系统内部取消路径：gRPC 取消与延迟取消消费按订单号直接取消，不做归属校验
func (l *TicketOrderLogicImpl) CancelOrder(ctx context.Context, orderNo int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	return l.cancel(ctx, detail)
}

// CancelOrderByUser 用户取消路径：先校验订单归属，不属于当前用户统一返回 4001，再复用同一取消实现
func (l *TicketOrderLogicImpl) CancelOrderByUser(ctx context.Context, orderNo, userId int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	if detail.Order.UserId != userId {
		return errorx.ErrOrderNotFound.Format(orderNo)
	}
	return l.cancel(ctx, detail)
}

// cancel 待支付订单取消：状态、释放任务与支付取消任务同事务落库，座位与关单由中继最终执行
func (l *TicketOrderLogicImpl) cancel(ctx context.Context, detail *aggregate.OrderDetail) error {
	orderNo := detail.Order.OrderNo
	// 待支付先抢占条件更新；未命中说明并发请求已抢先落库，重读终态后由下方同一张状态矩阵收口
	if detail.Order.OrderStatus == enum.OrderStatusNoPay {
		message := l.eventMessage(detail, enum.EventOrderCancelled)
		current, applied, err := l.transitAndEnqueue(ctx, detail, enum.OrderStatusNoPay,
			enum.OrderStatusCancelled, message)
		if err != nil {
			return err
		}
		if applied {
			return nil
		}
		detail.Order = current
	}
	switch detail.Order.OrderStatus {
	case enum.OrderStatusCancelled:
		return l.ensureEventMessage(ctx, detail, enum.EventOrderCancelled)
	case enum.OrderStatusRefunded:
		return l.ensureEventMessage(ctx, detail, enum.EventOrderRefunded)
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// RefundOrder 主动退款：仅本人已支付订单可退，状态、回补任务与支付退款任务同事务落库
func (l *TicketOrderLogicImpl) RefundOrder(ctx context.Context, orderNo, userId int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	if detail.Order.UserId != userId {
		return errorx.ErrOrderNotFound.Format(orderNo)
	}
	switch detail.Order.OrderStatus {
	case enum.OrderStatusRefunded:
		return l.ensureEventMessage(ctx, detail, enum.EventOrderRefunded)
	case enum.OrderStatusPayed:
		return l.doRefund(ctx, detail, enum.OrderStatusPayed)
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// doRefund 通用退款流程：把订单从 from 流转为已退款，退款事件消息与状态同事务写入；幂等返回 nil
func (l *TicketOrderLogicImpl) doRefund(ctx context.Context, detail *aggregate.OrderDetail, from enum.OrderStatus) error {
	message := l.eventMessage(detail, enum.EventOrderRefunded)
	current, applied, err := l.transitAndEnqueue(ctx, detail, from, enum.OrderStatusRefunded, message)
	if err != nil {
		return err
	}
	if applied {
		return nil
	}
	if current.OrderStatus == enum.OrderStatusRefunded {
		return l.ensureEventMessage(ctx, &aggregate.OrderDetail{Order: current, Tickets: detail.Tickets},
			enum.EventOrderRefunded)
	}
	return errorx.ErrOrderStatusInvalid.Format(detail.Order.OrderNo)
}

// transitAndEnqueue 在同一事务内条件更新订单状态并按 message_id 幂等写入一条领域事件消息：
// 状态未命中时回滚且不写消息，命中提交后立即尝试一次投递，失败交由中继重试
func (l *TicketOrderLogicImpl) transitAndEnqueue(ctx context.Context, detail *aggregate.OrderDetail,
	from, to enum.OrderStatus, message *entity.OutboxMessage) (*entity.Order, bool, error) {
	order := detail.Order
	if err := order.TransitTo(to); err != nil {
		return nil, false, err
	}
	err := l.repo.Do(ctx, func(txCtx context.Context) error {
		rows, err := l.repo.UpdateOrderStatus(txCtx, order.OrderNo, from, to)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errStatusNotApplied
		}
		return l.outbox.InsertMessage(txCtx, message)
	})
	if errors.Is(err, errStatusNotApplied) {
		fresh, err := l.repo.SelectOrderByNo(ctx, order.OrderNo)
		if err != nil {
			return nil, false, err
		}
		return fresh, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	l.dispatchBestEffort(ctx, message)
	return order, true, nil
}

// eventMessage 根据事件名称构造固化的领域事件消息
func (l *TicketOrderLogicImpl) eventMessage(detail *aggregate.OrderDetail, event string) *entity.OutboxMessage {
	payload := detail.OrderEventSeatPayload()
	switch event {
	case enum.EventOrderCancelled:
		return entity.NewOrderCancelledMessage(payload, detail.Order.PayChannel)
	case enum.EventOrderPaid:
		return entity.NewOrderPaidMessage(payload)
	case enum.EventOrderRefunded:
		return entity.NewOrderRefundedMessage(payload, detail.Order.OrderPrice, detail.Order.PayChannel)
	default:
		panic("未知的订单事件: " + event)
	}
}

// ensureEventMessage 终态请求补齐事件消息：消息不存在则写入，存在且待投递时立即尝试投递
func (l *TicketOrderLogicImpl) ensureEventMessage(ctx context.Context,
	detail *aggregate.OrderDetail, event string) error {
	message := l.eventMessage(detail, event)
	if err := l.outbox.InsertMessage(ctx, message); err != nil {
		return err
	}
	l.dispatchBestEffort(ctx, message)
	return nil
}

// dispatchBestEffort 事务提交后同步派发一次，失败只记录日志并保留任务待中继重试
func (l *TicketOrderLogicImpl) dispatchBestEffort(ctx context.Context, message *entity.OutboxMessage) {
	if l.dispatcher != nil {
		if err := l.dispatcher.DispatchOne(ctx, message); err != nil {
			logx.WithContext(ctx).Errorf("outbox 消息 %s 即时投递失败，保留待中继重试: %v", message.MessageId, err)
		}
	}
}

// loadOrderDetail 加载订单详情：订单头与票品明细组装为聚合根
func (l *TicketOrderLogicImpl) loadOrderDetail(ctx context.Context, orderNo int64) (*aggregate.OrderDetail, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	tickets, err := l.repo.ListOrderTickets(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	return &aggregate.OrderDetail{Order: order, Tickets: tickets}, nil
}
