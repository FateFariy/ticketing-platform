package logic

import (
	"context"
	"fmt"
	"strconv"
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

// DelayCancelPayload 延迟取消订单消息的 payload 结构
type DelayCancelPayload struct {
	OrderNo int64 `json:"orderNo"`
}

// TicketOrderLogicImpl 订单用例实现，状态写入只经聚合根 TransitTo
type TicketOrderLogicImpl struct {
	repo          adapter.TicketOrderRepository // 订单仓储
	inventory     adapter.SeatInventoryClient   // 座位库存端口
	programs      adapter.ProgramQueryClient    // 节目查询端口，读取限购阈值
	pay           adapter.PayClient             // 支付出站端口，发起支付
	lock          adapter.OrderLocker           // 下单策略锁端口
	delay         adapter.DelayQueue            // 延迟取消队列
	idempotency   adapter.IdempotencyGuard      // 创建订单短窗口幂等守卫，支付回调不使用
	now           func() time.Time              // 时钟注入
	payTimeout    time.Duration                 // 支付超时
	idempotentTTL time.Duration                 // 下单幂等窗口
	strategy      CreateOrderStrategy           // 下单策略
}

var _ TicketOrderLogic = (*TicketOrderLogicImpl)(nil)

// NewTicketOrderLogic 构造订单用例，非法策略返回错误由装配层拒绝启动
func NewTicketOrderLogic(repo adapter.TicketOrderRepository, inventory adapter.SeatInventoryClient,
	programs adapter.ProgramQueryClient, pay adapter.PayClient, lock adapter.OrderLocker, delay adapter.DelayQueue,
	idempotency adapter.IdempotencyGuard, now func() time.Time,
	payTimeout, idempotentTTL, lockTTL time.Duration, strategy string) (*TicketOrderLogicImpl, error) {
	if repo == nil || inventory == nil || programs == nil || pay == nil || lock == nil || delay == nil || idempotency == nil || now == nil {
		return nil, fmt.Errorf("order: 领域依赖不能为空")
	}
	l := &TicketOrderLogicImpl{
		repo:          repo,
		inventory:     inventory,
		programs:      programs,
		pay:           pay,
		lock:          lock,
		delay:         delay,
		idempotency:   idempotency,
		now:           now,
		payTimeout:    payTimeout,
		idempotentTTL: idempotentTTL,
	}
	strategyImpl, err := NewCreateOrderStrategy(strategy, l.createSync, lock, lockTTL)
	if err != nil {
		return nil, err
	}
	l.strategy = strategyImpl
	return l, nil
}

// CreateOrder 下单入口：短窗口幂等守卫包裹创建 Saga，窗口内同一请求只执行一次
func (l *TicketOrderLogicImpl) CreateOrder(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	key := cmd.IdempotencyKey()
	ok, err := l.idempotency.Acquire(ctx, key, l.idempotentTTL)
	if err != nil {
		return nil, err
	}
	if !ok {
		orderNo, err := l.idempotency.Load(ctx, key)
		if err != nil {
			return nil, err
		}
		if orderNo == 0 {
			return nil, common.ErrConcurrent
		}
		return l.loadOrderDetail(ctx, orderNo)
	}

	detail, err := l.strategy.Create(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if err := l.idempotency.Save(ctx, key, detail.Order.OrderNo, l.idempotentTTL); err != nil {
		return nil, err
	}
	return detail, nil
}

// createSync 创建 Saga：读取节目限购 → 限购校验 → 基因订单号 → 锁座 → 事务落库 → 失败补偿 → 延迟投递
func (l *TicketOrderLogicImpl) createSync(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	limit, err := l.programs.LimitPerUser(ctx, cmd.ProgramId)
	if err != nil {
		return nil, err
	}
	if limit > 0 {
		bought, err := l.repo.CountAccountOrders(ctx, cmd.UserId, cmd.ProgramId)
		if err != nil {
			return nil, err
		}
		if bought+cmd.Count > limit {
			return nil, errorx.ErrPurchaseLimitExceeded
		}
	}

	orderNo := utils.GetSnowflakeNextIDWithGene(cmd.UserId)
	seats, err := l.inventory.LockSeats(ctx, &vo.SeatSelection{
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
		return nil, err
	}

	detail := &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo:          orderNo,
			UserId:           cmd.UserId,
			ProgramId:        cmd.ProgramId,
			TicketCategoryId: cmd.TicketCategoryId,
			OrderStatus:      enum.OrderStatusNoPay,
			OrderPrice:       cmd.Price.Mul(common.NewFromInt(cmd.Count)),
			CreatedAt:        l.now(),
		},
		Tickets: buildOrderTickets(orderNo, cmd, seats),
	}

	fn := func(txCtx context.Context) error {
		if err := l.repo.InsertOrder(txCtx, detail.Order); err != nil {
			return err
		}
		return l.repo.InsertOrderTickets(txCtx, detail.Tickets)
	}
	if err = l.repo.Do(ctx, fn); err != nil {
		if relErr := l.inventory.ReleaseSeats(ctx, detail); relErr != nil {
			logx.WithContext(ctx).Errorf("补偿释放座位失败 orderNo=%d: %v", orderNo, relErr)
		}
		return nil, fmt.Errorf("落库订单 %d: %w", orderNo, err)
	}
	if err = l.delay.Push(ctx, enum.MsgTypeDelayCancel, strconv.FormatInt(orderNo, 10), DelayCancelPayload{OrderNo: orderNo}, l.payTimeout); err != nil {
		return nil, fmt.Errorf("投递延迟取消 %d: %w", orderNo, err)
	}
	return detail, nil
}

// GetOrder 按订单号查询详情并校验归属，不存在或不归属均返回 4001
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
	return &aggregate.OrderDetail{Order: order, Tickets: tickets}, nil
}

// ListOrders 按用户倒序查询订单头
func (l *TicketOrderLogicImpl) ListOrders(ctx context.Context, userId int64, status, page, pageSize int32) ([]*entity.Order, error) {
	return l.repo.ListOrders(ctx, userId, max(status, statusAll), page, pageSize)
}

// PayOrder 调 pay 发起支付并返回支付链接，成功后覆盖持久化渠道，本步骤不流转订单状态
func (l *TicketOrderLogicImpl) PayOrder(ctx context.Context, orderNo int64, channel string) (string, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return "", err
	}
	if order.OrderStatus != enum.OrderStatusNoPay {
		return "", errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
	payUrl, err := l.pay.InitiatePay(ctx, orderNo, order.OrderPrice.StringFixed(2), channel)
	if err != nil {
		return "", err
	}
	if err = l.repo.UpdateOrder(ctx, orderNo, &entity.Order{PayChannel: channel}); err != nil {
		return "", err
	}
	return payUrl, nil
}

// CancelOrder 待支付订单先关闭支付单再取消并释放座位，条件更新裁定并发，重复取消幂等
func (l *TicketOrderLogicImpl) CancelOrder(ctx context.Context, orderNo int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	switch detail.Order.OrderStatus {
	case enum.OrderStatusCancelled, enum.OrderStatusRefunded:
		return nil
	case enum.OrderStatusPayed:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	case enum.OrderStatusNoPay:
		if detail.Order.PayChannel != "" {
			if err = l.pay.CancelPay(ctx, orderNo, detail.Order.PayChannel); err != nil {
				return err
			}
		}
		current, applied, err := l.transit(ctx, detail.Order, enum.OrderStatusNoPay, enum.OrderStatusCancelled)
		if err != nil {
			return err
		}
		if applied {
			return l.inventory.ReleaseSeats(ctx, detail)
		}
		switch current.OrderStatus {
		case enum.OrderStatusCancelled, enum.OrderStatusRefunded:
			return nil
		default:
			return errorx.ErrOrderStatusInvalid.Format(orderNo)
		}
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// RefundOrder 主动退款：仅本人已支付订单可退，先调 pay 退款成功后再流转为已退款，不回补座位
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
		return nil
	case enum.OrderStatusPayed:
		return l.doRefund(ctx, detail, enum.OrderStatusPayed)
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// PayNotify 支付回调：待支付推进为已支付，重复回调幂等，已取消迟到回调进入自动退款
func (l *TicketOrderLogicImpl) PayNotify(ctx context.Context, orderNo int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	switch detail.Order.OrderStatus {
	case enum.OrderStatusPayed, enum.OrderStatusRefunded:
		return nil
	case enum.OrderStatusCancelled:
		return l.doRefund(ctx, detail, enum.OrderStatusCancelled)
	case enum.OrderStatusNoPay:
		current, applied, err := l.transit(ctx, detail.Order, enum.OrderStatusNoPay, enum.OrderStatusPayed)
		if err != nil {
			return err
		}
		if applied {
			return l.inventory.ConfirmSeats(ctx, detail)
		}
		switch current.OrderStatus {
		case enum.OrderStatusPayed, enum.OrderStatusRefunded:
			return nil
		case enum.OrderStatusCancelled:
			return l.doRefund(ctx, &aggregate.OrderDetail{Order: current, Tickets: detail.Tickets}, enum.OrderStatusCancelled)
		default:
			return errorx.ErrOrderStatusInvalid.Format(orderNo)
		}
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// doRefund 通用退款流程：按持久化渠道调 pay 退款（渠道为空告警跳过），
// 再把订单从 from 流转为已退款，条件更新命中时用传入聚合回补座位，未命中时重读终态裁定；幂等返回 nil
func (l *TicketOrderLogicImpl) doRefund(ctx context.Context, detail *aggregate.OrderDetail, from enum.OrderStatus) error {
	if detail.Order.PayChannel == "" {
		logx.Warnf("订单 %d 未持久化支付渠道，跳过支付退款", detail.Order.OrderNo)
	} else if err := l.pay.RefundPay(ctx, detail.Order.OrderNo, detail.Order.OrderPrice.StringFixed(2), detail.Order.PayChannel); err != nil {
		return err
	}
	current, applied, err := l.transit(ctx, detail.Order, from, enum.OrderStatusRefunded)
	if err != nil {
		return err
	}
	if applied {
		if relErr := l.inventory.ReclaimSeats(ctx, detail); relErr != nil {
			logx.WithContext(ctx).Errorf("退款 %d 回补座位失败: %v", detail.Order.OrderNo, relErr)
		}
		return nil
	}
	if current.OrderStatus == enum.OrderStatusRefunded {
		// 并发对手已退款，直接幂等返回，不再回补
		return nil
	}
	return errorx.ErrOrderStatusInvalid.Format(detail.Order.OrderNo)
}

// transit 经聚合根校验后条件更新状态：命中返回本次落库的订单，未命中重读并发胜出者写入的订单
func (l *TicketOrderLogicImpl) transit(ctx context.Context, order *entity.Order, from, to enum.OrderStatus) (*entity.Order, bool, error) {
	if err := order.TransitTo(to); err != nil {
		return nil, false, err
	}
	rows, err := l.repo.UpdateOrderStatus(ctx, order.OrderNo, from, to)
	if err != nil {
		return nil, false, err
	}
	if rows > 0 {
		return order, true, nil
	}
	fresh, err := l.repo.SelectOrderByNo(ctx, order.OrderNo)
	if err != nil {
		return nil, false, err
	}
	return fresh, false, nil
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

func buildOrderTickets(orderNo int64, cmd *vo.OrderCommand, seats []*vo.LockedSeat) []*entity.OrderTicket {
	tickets := make([]*entity.OrderTicket, 0, len(seats))
	for _, seat := range seats {
		price := seat.Price
		if price.IsZero() {
			price = cmd.Price
		}
		tickets = append(tickets, &entity.OrderTicket{
			OrderNo:          orderNo,
			UserId:           cmd.UserId,
			ProgramId:        cmd.ProgramId,
			TicketCategoryId: utils.DefaultIfZero(seat.TicketCategoryId, cmd.TicketCategoryId),
			SeatId:           seat.SeatId,
			RowNo:            seat.RowNo,
			ColNo:            seat.ColNo,
			Price:            price,
			OrderStatus:      enum.OrderStatusNoPay,
		})
	}
	return tickets
}
