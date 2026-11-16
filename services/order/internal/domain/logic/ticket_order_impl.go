package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/rediskey"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence/model"
)

const (
	statusAll     int32 = -1
	idemCreateKey       = "idem:create:%d:%d:%d" // 创建幂等键模板，含用户、节目、票档三个整数占位符
)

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
	lock          adapter.OrderLocker           // 订单锁端口
	delay         adapter.DelayQueue            // 延迟取消队列
	idempotency   adapter.IdempotencyGuard      // 下单幂等守卫
	now           func() time.Time              // 时钟注入
	payTimeout    time.Duration                 // 支付超时
	idempotentTTL time.Duration                 // 下单幂等窗口
	lockTTL       time.Duration                 // 订单锁 TTL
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
		lockTTL:       lockTTL,
	}
	strategyImpl, err := NewCreateOrderStrategy(strategy, l.createSync, lock, lockTTL)
	if err != nil {
		return nil, err
	}
	l.strategy = strategyImpl
	return l, nil
}

// CreateOrder 下单入口：幂等去重后按策略执行创建 Saga
func (l *TicketOrderLogicImpl) CreateOrder(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	key := idempotencyKey(cmd)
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
		return l.loadOrder(ctx, orderNo)
	}
	order, err := l.strategy.Create(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if err := l.idempotency.Save(ctx, key, order.Order.OrderNo, l.idempotentTTL); err != nil {
		return nil, err
	}
	return order, nil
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
		ProgramId:        cmd.ProgramId,
		TicketCategoryId: cmd.TicketCategoryId,
		Type:             cmd.Type,
		SeatIds:          cmd.SeatIds,
		Count:            cmd.Count,
		Price:            cmd.Price,
		UserId:           cmd.UserId,
		Identifier:       strconv.FormatInt(orderNo, 10),
	})
	if err != nil {
		return nil, err
	}

	order := &aggregate.OrderDetail{
		Order: entity.Order{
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

	err = l.repo.Do(ctx, func(txCtx context.Context) error {
		if err := l.repo.InsertOrder(txCtx, &order.Order); err != nil {
			return err
		}
		return l.repo.InsertOrderTickets(txCtx, order.Tickets)
	})
	if err != nil {
		if relErr := l.inventory.ReleaseSeats(ctx, order); relErr != nil {
			logx.WithContext(ctx).Errorf("补偿释放座位失败 orderNo=%d: %v", orderNo, relErr)
		}
		return nil, fmt.Errorf("落库订单 %d: %w", orderNo, err)
	}
	payload, marshalErr := json.Marshal(DelayCancelPayload{OrderNo: orderNo})
	if marshalErr != nil {
		return nil, fmt.Errorf("序列化延迟取消 payload %d: %w", orderNo, marshalErr)
	}
	if err := l.delay.Push(ctx, model.MsgTypeDelayCancel, strconv.FormatInt(orderNo, 10), common.JSON(payload), l.payTimeout); err != nil {
		return nil, fmt.Errorf("投递延迟取消 %d: %w", orderNo, err)
	}
	return order, nil
}

// GetOrder 按订单号查询详情并校验归属，不存在或不归属均返回 4001
func (l *TicketOrderLogicImpl) GetOrder(ctx context.Context, orderNo, userId int64) (*aggregate.OrderDetail, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if userId > 0 && order.UserId != userId {
		return nil, errorx.ErrOrderNotFound.Format(orderNo)
	}
	tickets, err := l.repo.ListOrderTickets(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	return &aggregate.OrderDetail{Order: *order, Tickets: tickets}, nil
}

// ListOrders 归一化分页后按用户倒序查询订单头
func (l *TicketOrderLogicImpl) ListOrders(ctx context.Context, userId int64, status, page, pageSize int32) ([]*entity.Order, error) {
	return l.repo.ListOrders(ctx, userId, max(status, statusAll), page, pageSize)
}

// PayOrder 调 pay 发起支付并返回支付链接，不流转订单状态；订单不存在或已支付时不发起
func (l *TicketOrderLogicImpl) PayOrder(ctx context.Context, orderNo int64) (string, error) {
	order, err := l.loadOrder(ctx, orderNo)
	if err != nil {
		return "", err
	}
	if order.Order.OrderStatus != enum.OrderStatusNoPay {
		return "", errorx.ErrOrderStatusInvalid.Format(orderNo)
	}
	payUrl, _, err := l.pay.InitiatePay(ctx, orderNo, order.Order.OrderPrice.StringFixed(2), "")
	return payUrl, err
}

// CancelOrder 待支付订单取消并释放座位，重复取消幂等
func (l *TicketOrderLogicImpl) CancelOrder(ctx context.Context, orderNo int64) error {
	return l.withOrderLock(ctx, orderNo, func(lockCtx context.Context) error {
		order, err := l.loadOrder(lockCtx, orderNo)
		if err != nil {
			return err
		}
		if order.Order.OrderStatus == enum.OrderStatusCancelled {
			return nil
		}
		if err := l.transit(lockCtx, order, enum.OrderStatusCancelled); err != nil {
			return err
		}
		return l.inventory.ReleaseSeats(lockCtx, order)
	})
}

// PayNotify 支付回调：待支付推进为已支付，重复回调幂等，已取消迟到回调进入自动退款
func (l *TicketOrderLogicImpl) PayNotify(ctx context.Context, orderNo int64) error {
	return l.withOrderLock(ctx, orderNo, func(lockCtx context.Context) error {
		order, err := l.loadOrder(lockCtx, orderNo)
		if err != nil {
			return err
		}
		switch order.Order.OrderStatus {
		case enum.OrderStatusPayed, enum.OrderStatusRefunded:
			return nil
		case enum.OrderStatusCancelled:
			return l.transit(lockCtx, order, enum.OrderStatusRefunded)
		case enum.OrderStatusNoPay:
			if err := l.transit(lockCtx, order, enum.OrderStatusPayed); err != nil {
				return err
			}
			return l.inventory.ConfirmSeats(lockCtx, order)
		default:
			return errorx.ErrOrderStatusInvalid.Format(orderNo)
		}
	})
}

// withOrderLock 锁内读取状态后再流转，锁释放失败只记日志
func (l *TicketOrderLogicImpl) withOrderLock(ctx context.Context, orderNo int64, fn func(context.Context) error) error {
	key := rediskey.RedisKeyBuild(rediskey.OrderLock, orderNo)
	lock, ok, err := l.lock.TryLock(ctx, key, l.lockTTL)
	if err != nil {
		return err
	}
	if !ok {
		return common.ErrConcurrent
	}
	defer func() {
		if err := lock.Unlock(ctx); err != nil {
			logx.WithContext(ctx).Errorf("释放订单锁 %s 失败: %v", key, err)
		}
	}()
	return fn(ctx)
}

func (l *TicketOrderLogicImpl) loadOrder(ctx context.Context, orderNo int64) (*aggregate.OrderDetail, error) {
	order, err := l.repo.SelectOrderByNo(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	tickets, err := l.repo.ListOrderTickets(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	return &aggregate.OrderDetail{Order: *order, Tickets: tickets}, nil
}

func (l *TicketOrderLogicImpl) transit(ctx context.Context, order *aggregate.OrderDetail, to enum.OrderStatus) error {
	if err := order.Order.TransitTo(to); err != nil {
		return err
	}
	if err := l.repo.UpdateOrderStatus(ctx, order.Order.OrderNo, to); err != nil {
		return fmt.Errorf("更新订单 %d 状态: %w", order.Order.OrderNo, err)
	}
	return nil
}

func buildOrderTickets(orderNo int64, cmd *vo.OrderCommand, seats []*vo.LockedSeat) []*entity.OrderTicket {
	tickets := make([]*entity.OrderTicket, 0, len(seats))
	for _, seat := range seats {
		categoryId := seat.TicketCategoryId
		if categoryId == 0 {
			categoryId = cmd.TicketCategoryId
		}
		price := seat.Price
		if price.IsZero() {
			price = cmd.Price
		}
		tickets = append(tickets, &entity.OrderTicket{
			OrderNo:          orderNo,
			UserId:           cmd.UserId,
			ProgramId:        cmd.ProgramId,
			TicketCategoryId: categoryId,
			SeatId:           seat.SeatId,
			RowNo:            seat.RowNo,
			ColNo:            seat.ColNo,
			Price:            price,
			OrderStatus:      enum.OrderStatusNoPay,
		})
	}
	return tickets
}

// idempotencyKey 由用户、节目与票档生成幂等键，三段整数以冒号分隔无歧义。
func idempotencyKey(cmd *vo.OrderCommand) string {
	return fmt.Sprintf(idemCreateKey, cmd.UserId, cmd.ProgramId, cmd.TicketCategoryId)
}
