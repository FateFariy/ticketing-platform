package logic

import (
	"context"
	"errors"
	"fmt"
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

const (
	statusAll int32 = -1
)

// errStatusNotApplied 条件更新未命中，用于让事务回滚且不写入重复任务
var errStatusNotApplied = errors.New("订单状态条件更新未命中")

// TicketOrderLogicImpl 订单用例实现，状态写入只经聚合根 TransitTo
type TicketOrderLogicImpl struct {
	repo             adapter.TicketOrderRepository // 订单仓储
	outbox           adapter.OutboxRepository      // outbox 仓储，负责消息落库与状态推进
	inventory        adapter.SeatInventoryClient   // 座位库存端口
	programs         adapter.ProgramQueryClient    // 节目查询端口，读取限购阈值
	pay              adapter.PayClient             // 支付出站端口，发起支付
	lock             adapter.OrderLocker           // 下单策略锁端口
	idempotency      adapter.IdempotencyGuard      // 创建订单短窗口幂等守卫，支付回调不使用
	dispatcher       OutboxDispatcher              // 提交后快路径派发端口，nil 表示关闭
	now              func() time.Time              // 时钟注入
	payTimeout       time.Duration                 // 支付超时
	idempotentTTL    time.Duration                 // 下单幂等窗口
	guardGracePeriod time.Duration                 // 锁座守卫宽限期，到期后中继介入释放
	strategy         CreateOrderStrategy           // 下单策略
}

var _ TicketOrderLogic = (*TicketOrderLogicImpl)(nil)

// NewTicketOrderLogic 构造订单用例，非法策略返回错误由装配层拒绝启动
func NewTicketOrderLogic(repo adapter.TicketOrderRepository, outbox adapter.OutboxRepository,
	inventory adapter.SeatInventoryClient, programs adapter.ProgramQueryClient, pay adapter.PayClient,
	lock adapter.OrderLocker, idempotency adapter.IdempotencyGuard, dispatcher OutboxDispatcher,
	now func() time.Time, payTimeout, idempotentTTL, lockTTL, guardGracePeriod time.Duration,
	strategy string) (*TicketOrderLogicImpl, error) {
	l := &TicketOrderLogicImpl{
		repo:             repo,
		outbox:           outbox,
		inventory:        inventory,
		programs:         programs,
		pay:              pay,
		lock:             lock,
		idempotency:      idempotency,
		dispatcher:       dispatcher,
		now:              now,
		payTimeout:       payTimeout,
		idempotentTTL:    idempotentTTL,
		guardGracePeriod: guardGracePeriod,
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
	var detail *aggregate.OrderDetail
	var orderNo int64

	_, err := l.idempotency.TryAcquire(ctx, cmd.IdempotencyKey(), l.idempotentTTL,
		&orderNo, func() error {
			d, err := l.strategy.Create(ctx, cmd)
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
	return l.loadOrderDetail(ctx, orderNo)
}

// createSync 创建 Saga：读取节目限购 → 限购校验 → 基因订单号 → 守卫先落库 → 锁座 → 事务落库并以守卫作互斥令牌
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
	// 锁座前独立事务写入守卫：进程崩溃或锁座 RPC 超时但服务端已锁成功时，
	// 守卫用 MsgTypeSeatRelease + 特殊 message_id <orderNo>:guard，中继按订单标识兜底释放
	p := utils.Pointer(l.now().Add(l.guardGracePeriod))
	guardMsg := entity.NewSeatLockGuardMessage(orderNo, cmd.UserId, cmd.ProgramId, cmd.TicketCategoryId, p)
	if err := l.outbox.InsertMessage(ctx, guardMsg); err != nil {
		return nil, fmt.Errorf("写入锁座守卫 %d: %w", orderNo, err)
	}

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
	delayMessage := entity.NewDelayCancelMessage(&vo.DelayCancelPayload{
		OrderNo: orderNo,
		DueAt:   l.now().Add(l.payTimeout),
	})
	// 守卫置已消费作为创建方与中继的互斥令牌：
	// 条件更新放在事务最后，避免中继抢占被创建事务行锁阻塞整段时长
	fn := func(txCtx context.Context) error {
		if err := l.repo.InsertOrder(txCtx, detail.Order); err != nil {
			return err
		}
		if err := l.repo.InsertOrderTickets(txCtx, detail.Tickets); err != nil {
			return err
		}
		if err := l.outbox.InsertMessage(txCtx, delayMessage); err != nil {
			return err
		}
		rows, err := l.outbox.UpdateMessageSuperseded(txCtx, guardMsg.MessageId)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errStatusNotApplied
		}
		return nil
	}
	if err = l.repo.Do(ctx, fn); err != nil {
		// 创建失败：同步释放座位让用户立即可重试，守卫保留兜底
		l.releaseByOrderNo(ctx, orderNo, cmd.ProgramId, cmd.TicketCategoryId)
		return nil, fmt.Errorf("落库订单 %d: %w", orderNo, err)
	}
	return detail, nil
}

// releaseByOrderNo 按订单标识释放库存侧锁定的座位（ReleaseSeats 空 Tickets 时内部按订单标识定位），失败时只记录日志并保留守卫兜底
func (l *TicketOrderLogicImpl) releaseByOrderNo(ctx context.Context, orderNo, programId, ticketCategoryId int64) {
	if err := l.inventory.ReleaseSeats(context.WithoutCancel(ctx), &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo:          orderNo,
			ProgramId:        programId,
			TicketCategoryId: ticketCategoryId,
		},
	}); err != nil {
		logx.WithContext(ctx).Errorf("订单 %d 创建失败后同步释放座位失败，守卫将继续兜底: %v", orderNo, err)
	}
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

// PayOrder 调 pay 发起支付并返回支付链接，先持久化渠道再发起支付，本步骤不流转订单状态
func (l *TicketOrderLogicImpl) PayOrder(ctx context.Context, orderNo int64, channel string) (string, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return "", err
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
		current, applied, err := l.transitAndEnqueue(ctx, detail, enum.OrderStatusNoPay,
			enum.OrderStatusPayed, enum.SeatOperateConfirm, nil)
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
		return l.ensureSeatTask(ctx, detail, enum.SeatOperateConfirm)
	case enum.OrderStatusCancelled:
		return l.doRefund(ctx, detail, enum.OrderStatusCancelled)
	case enum.OrderStatusRefunded:
		return l.ensureTerminalTasks(ctx, detail, enum.SeatOperateRefund, detail.Order.PayRefundMessage())
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// CancelOrder 待支付订单取消：状态、释放任务与支付取消任务同事务落库，座位与关单由中继最终执行
func (l *TicketOrderLogicImpl) CancelOrder(ctx context.Context, orderNo int64) error {
	detail, err := l.loadOrderDetail(ctx, orderNo)
	if err != nil {
		return err
	}
	// 待支付先抢占条件更新；未命中说明并发请求已抢先落库，重读终态后由下方同一张状态矩阵收口
	if detail.Order.OrderStatus == enum.OrderStatusNoPay {
		current, applied, err := l.transitAndEnqueue(ctx, detail, enum.OrderStatusNoPay,
			enum.OrderStatusCancelled, enum.SeatOperateRelease, detail.Order.PayCancelMessage())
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
		return l.ensureTerminalTasks(ctx, detail, enum.SeatOperateRelease, detail.Order.PayCancelMessage())
	case enum.OrderStatusRefunded:
		return l.ensureSeatTask(ctx, detail, enum.SeatOperateRelease)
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
		return l.ensureTerminalTasks(ctx, detail, enum.SeatOperateRefund, detail.Order.PayRefundMessage())
	case enum.OrderStatusPayed:
		return l.doRefund(ctx, detail, enum.OrderStatusPayed)
	default:
		return errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
}

// doRefund 通用退款流程：把订单从 from 流转为已退款，回补任务与支付退款任务同事务写入；幂等返回 nil
func (l *TicketOrderLogicImpl) doRefund(ctx context.Context, detail *aggregate.OrderDetail, from enum.OrderStatus) error {
	current, applied, err := l.transitAndEnqueue(ctx, detail, from, enum.OrderStatusRefunded,
		enum.SeatOperateRefund, detail.Order.PayRefundMessage())
	if err != nil {
		return err
	}
	if applied {
		return nil
	}
	if current.OrderStatus == enum.OrderStatusRefunded {
		return l.ensureTerminalTasks(ctx, &aggregate.OrderDetail{Order: current, Tickets: detail.Tickets},
			enum.SeatOperateRefund, current.PayRefundMessage())
	}
	return errorx.ErrOrderStatusInvalid.Format(detail.Order.OrderNo)
}

// transitAndEnqueue 在同一事务内条件更新订单状态并按 message_id 幂等写入座位任务与可选的支付任务：
// 状态未命中时回滚且不写消息，命中提交后立即尝试一次投递，失败交由中继重试
func (l *TicketOrderLogicImpl) transitAndEnqueue(ctx context.Context, detail *aggregate.OrderDetail,
	from, to enum.OrderStatus, operate enum.SeatOperateType, payMessage *entity.OutboxMessage) (*entity.Order, bool, error) {
	order := detail.Order
	if err := order.TransitTo(to); err != nil {
		return nil, false, err
	}
	message := entity.NewSeatTaskMessage(detail.SeatTaskPayload(), operate)
	err := l.repo.Do(ctx, func(txCtx context.Context) error {
		rows, err := l.repo.UpdateOrderStatus(txCtx, order.OrderNo, from, to)
		if err != nil {
			return err
		}
		if rows == 0 {
			return errStatusNotApplied
		}
		if err = l.outbox.InsertMessage(txCtx, message); err != nil {
			return err
		}
		if payMessage == nil {
			return nil
		}
		return l.outbox.InsertMessage(txCtx, payMessage)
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
	if payMessage != nil {
		l.dispatchBestEffort(ctx, payMessage)
	}
	return order, true, nil
}

// ensureTerminalTasks 终态补齐：座位任务与可选支付消息按需写入；payMessage 为 nil 时跳过支付侧
func (l *TicketOrderLogicImpl) ensureTerminalTasks(ctx context.Context, detail *aggregate.OrderDetail,
	operate enum.SeatOperateType, payMessage *entity.OutboxMessage) error {
	if err := l.ensureSeatTask(ctx, detail, operate); err != nil {
		return err
	}
	if payMessage == nil {
		return nil
	}
	return l.ensureMessage(ctx, payMessage)
}

// ensureSeatTask 终态请求补齐座位任务：任务不存在则写入，存在且待投递时立即尝试投递
func (l *TicketOrderLogicImpl) ensureSeatTask(ctx context.Context, detail *aggregate.OrderDetail,
	operate enum.SeatOperateType) error {
	message := entity.NewSeatTaskMessage(detail.SeatTaskPayload(), operate)
	return l.ensureMessage(ctx, message)
}

// ensureMessage 终态补齐
func (l *TicketOrderLogicImpl) ensureMessage(ctx context.Context, message *entity.OutboxMessage) error {
	if err := l.outbox.InsertMessage(ctx, message); err != nil {
		return err
	}
	l.dispatchBestEffort(ctx, message)
	return nil
}

// dispatchBestEffort 事务提交后同步派发一次，失败只记录日志并保留任务待中继重试
func (l *TicketOrderLogicImpl) dispatchBestEffort(ctx context.Context, message *entity.OutboxMessage) {
	if err := l.dispatcher.DispatchOne(ctx, message); err != nil {
		logx.WithContext(ctx).Errorf("outbox 消息 %s 即时投递失败，保留待中继重试: %v", message.MessageId, err)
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
