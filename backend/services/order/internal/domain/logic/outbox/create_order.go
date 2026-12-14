package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

// CreateOrderHandler 处理创建订单消息：回查 program 三态后落库、静默终结或补偿
type CreateOrderHandler struct {
	repo         adapter.TicketOrderRepository
	outbox       adapter.OutboxRepository
	inventory    adapter.SeatInventoryClient
	programs     adapter.ProgramQueryClient
	limitCounter adapter.LimitCounter
	maxRetry     int8
	payTimeout   time.Duration
	now          func() time.Time
}

var _ Handler = (*CreateOrderHandler)(nil)

// MessageType 返回创建订单消息类型
func (h *CreateOrderHandler) MessageType() enum.MsgType { return enum.MsgTypeOrderCreated }

// NewCreateOrderHandler 构造创建订单消息处理器
func NewCreateOrderHandler(repo adapter.TicketOrderRepository, outbox adapter.OutboxRepository,
	inventory adapter.SeatInventoryClient, programs adapter.ProgramQueryClient,
	limitCounter adapter.LimitCounter, maxRetry int8, payTimeout time.Duration,
	now func() time.Time) *CreateOrderHandler {
	return &CreateOrderHandler{
		repo:         repo,
		outbox:       outbox,
		inventory:    inventory,
		programs:     programs,
		limitCounter: limitCounter,
		maxRetry:     maxRetry,
		payTimeout:   payTimeout,
		now:          now,
	}
}

// Handle 回查 program 锁座结果三态：locked 落库，failed 静默终结，pending 退避重试或死信补偿
func (h *CreateOrderHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	var payload vo.CreateOrderPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return fmt.Errorf("%w: 解析创建订单消息 %s: %v", errorx.ErrUnrecoverable, message.MessageId, err)
	}
	state, seats, err := h.programs.GetLockResult(ctx, payload.ProgramId, payload.OrderNo, payload.TicketCategoryId)
	if err != nil {
		return fmt.Errorf("回查订单 %d 锁座结果: %w", payload.OrderNo, err)
	}
	switch state {
	case enum.LockResultStateLocked:
		return h.commitReady(ctx, message, &payload, seats)
	case enum.LockResultStateFailed:
		return nil
	case enum.LockResultStatePending:
		if message.RetryCount+1 >= h.maxRetry {
			if err := h.compensate(ctx, &payload); err != nil {
				return err
			}
			return fmt.Errorf("%w: 回查订单 %d 状态持续 pending 重试耗尽", errorx.ErrUnrecoverable, payload.OrderNo)
		}
		return fmt.Errorf("回查订单 %d 锁座结果仍为 pending，待重试", payload.OrderNo)
	default:
		return fmt.Errorf("回查订单 %d 返回未知锁座结果 %d", payload.OrderNo, state)
	}
}

// commitReady 处理 locked 消息：幂等落库订单头、明细与延迟取消消息
func (h *CreateOrderHandler) commitReady(ctx context.Context, message *entity.OutboxMessage,
	payload *vo.CreateOrderPayload, seats []*vo.LockedSeat) error {
	_, err := h.repo.SelectOrderByNo(ctx, payload.OrderNo)
	if err == nil {
		return nil
	}
	if !errors.Is(err, errorx.ErrOrderNotFound) {
		return fmt.Errorf("查询订单 %d 判断幂等: %w", payload.OrderNo, err)
	}

	now := h.now()
	dueAt := now.Add(h.payTimeout)
	detail := &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo:          payload.OrderNo,
			UserId:           payload.UserId,
			ProgramId:        payload.ProgramId,
			TicketCategoryId: payload.TicketCategoryId,
			TicketCount:      int32(payload.Count),
			OrderStatus:      enum.OrderStatusNoPay,
			OrderPrice:       payload.Price.Mul(common.NewFromInt(payload.Count)),
			CreatedAt:        now,
			PayDeadline:      dueAt,
		},
		Tickets: buildTicketsFromSeats(payload, seats),
	}
	delayMessage := entity.NewDelayCancelMessage(&vo.DelayCancelPayload{
		OrderNo: payload.OrderNo,
		DueAt:   dueAt,
	})
	fn := func(txCtx context.Context) error {
		if err := h.repo.InsertOrder(txCtx, detail.Order); err != nil {
			return err
		}
		if err := h.repo.InsertOrderTickets(txCtx, detail.Tickets); err != nil {
			return err
		}
		return h.outbox.InsertMessage(txCtx, delayMessage)
	}
	if err = h.repo.Do(ctx, fn); err != nil {
		return h.handleCommitFailure(ctx, message, payload, err)
	}
	return nil
}

// handleCommitFailure 处理落库失败：达重试上限时补偿并交中继标记死信
func (h *CreateOrderHandler) handleCommitFailure(ctx context.Context, message *entity.OutboxMessage,
	payload *vo.CreateOrderPayload, cause error) error {
	if message.RetryCount+1 < h.maxRetry {
		return fmt.Errorf("落库订单 %d: %w", payload.OrderNo, cause)
	}
	if err := h.compensate(ctx, payload); err != nil {
		return err
	}
	return fmt.Errorf("%w: 落库订单 %d 重试耗尽: %v", errorx.ErrUnrecoverable, payload.OrderNo, cause)
}

// compensate 死信补偿：幂等释放座位并扣减限购计数，使用脱离请求取消的上下文
func (h *CreateOrderHandler) compensate(ctx context.Context, payload *vo.CreateOrderPayload) error {
	compensateCtx := context.WithoutCancel(ctx)
	if err := h.inventory.ReleaseSeats(compensateCtx, &aggregate.OrderDetail{Order: &entity.Order{
		OrderNo:          payload.OrderNo,
		UserId:           payload.UserId,
		ProgramId:        payload.ProgramId,
		TicketCategoryId: payload.TicketCategoryId,
	}}); err != nil {
		return fmt.Errorf("死信补偿释放座位 %d: %w", payload.OrderNo, err)
	}
	if err := h.limitCounter.Release(compensateCtx, payload.UserId, payload.ProgramId,
		payload.OrderNo, payload.Count); err != nil {
		return fmt.Errorf("死信补偿扣减限购计数 %d: %w", payload.OrderNo, err)
	}
	return nil
}

// buildTicketsFromSeats 由回查座位明细构建订单票务，零值价格与票档回退到受理 payload
func buildTicketsFromSeats(payload *vo.CreateOrderPayload, seats []*vo.LockedSeat) []*entity.OrderTicket {
	tickets := make([]*entity.OrderTicket, 0, len(seats))
	for _, seat := range seats {
		price := seat.Price
		if price.IsZero() {
			price = payload.Price
		}
		tickets = append(tickets, &entity.OrderTicket{
			OrderNo:          payload.OrderNo,
			UserId:           payload.UserId,
			ProgramId:        payload.ProgramId,
			TicketCategoryId: utils.DefaultIfZero(seat.TicketCategoryId, payload.TicketCategoryId),
			SeatId:           seat.SeatId,
			RowNo:            seat.RowNo,
			ColNo:            seat.ColNo,
			Price:            price,
			OrderStatus:      enum.OrderStatusNoPay,
		})
	}
	return tickets
}
