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

// CreateOrderHandler 处理创建订单消息：ready 落库，pending 幂等释放座位
type CreateOrderHandler struct {
	repo         adapter.TicketOrderRepository
	outbox       adapter.OutboxRepository
	inventory    adapter.SeatInventoryClient
	limitCounter adapter.LimitCounter
	maxRetry     int8
	payTimeout   time.Duration
	now          func() time.Time
}

var _ Handler = (*CreateOrderHandler)(nil)

// NewCreateOrderHandler 构造创建订单消息处理器
func NewCreateOrderHandler(repo adapter.TicketOrderRepository, outbox adapter.OutboxRepository,
	inventory adapter.SeatInventoryClient, limitCounter adapter.LimitCounter,
	maxRetry int8, payTimeout time.Duration, now func() time.Time) *CreateOrderHandler {
	return &CreateOrderHandler{
		repo:         repo,
		outbox:       outbox,
		inventory:    inventory,
		limitCounter: limitCounter,
		maxRetry:     maxRetry,
		payTimeout:   payTimeout,
		now:          now,
	}
}

// MessageType 返回处理的消息类型
func (h *CreateOrderHandler) MessageType() enum.MsgType {
	return enum.MsgTypeCreateOrder
}

// Handle 按 payload stage 分派：ready 落库，pending 幂等释放
func (h *CreateOrderHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	var payload vo.CreateOrderPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return fmt.Errorf("%w: 解析创建订单消息 %s: %v", ErrUnrecoverable, message.MessageId, err)
	}
	if payload.Stage != enum.CreateOrderStageReady {
		return h.releasePending(ctx, &payload)
	}
	return h.commitReady(ctx, message, &payload)
}

// releasePending 处理 pending 消息：按订单标识幂等释放座位，不落库不告警
func (h *CreateOrderHandler) releasePending(ctx context.Context, payload *vo.CreateOrderPayload) error {
	if err := h.inventory.ReleaseSeats(ctx, &aggregate.OrderDetail{Order: &entity.Order{
		OrderNo:          payload.OrderNo,
		UserId:           payload.UserId,
		ProgramId:        payload.ProgramId,
		TicketCategoryId: payload.TicketCategoryId,
	}}); err != nil {
		return fmt.Errorf("释放未就绪订单 %d 座位: %w", payload.OrderNo, err)
	}
	return nil
}

// commitReady 处理 ready 消息：幂等落库订单头、明细与延迟取消消息
func (h *CreateOrderHandler) commitReady(ctx context.Context, message *entity.OutboxMessage,
	payload *vo.CreateOrderPayload) error {
	_, err := h.repo.SelectOrderByNo(ctx, payload.OrderNo)
	if err == nil {
		return nil
	}
	if !errors.Is(err, errorx.ErrOrderNotFound) {
		return fmt.Errorf("查询订单 %d 判断幂等: %w", payload.OrderNo, err)
	}

	detail := &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo:          payload.OrderNo,
			UserId:           payload.UserId,
			ProgramId:        payload.ProgramId,
			TicketCategoryId: payload.TicketCategoryId,
			TicketCount:      int32(payload.Count),
			OrderStatus:      enum.OrderStatusNoPay,
			OrderPrice:       payload.Price.Mul(common.NewFromInt(payload.Count)),
			CreatedAt:        h.now(),
		},
		Tickets: buildTicketsFromPayload(payload),
	}
	dueAt := h.now().Add(h.payTimeout)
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

// handleCommitFailure 处理落库失败：达重试上限时释放座位并扣减限购计数，交中继标记死信
func (h *CreateOrderHandler) handleCommitFailure(ctx context.Context, message *entity.OutboxMessage,
	payload *vo.CreateOrderPayload, cause error) error {
	if message.RetryCount+1 < h.maxRetry {
		return fmt.Errorf("落库订单 %d: %w", payload.OrderNo, cause)
	}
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
	return fmt.Errorf("%w: 落库订单 %d 重试耗尽: %v", ErrUnrecoverable, payload.OrderNo, cause)
}

// buildTicketsFromPayload 由 ready payload 的座位明细构建订单票务
func buildTicketsFromPayload(payload *vo.CreateOrderPayload) []*entity.OrderTicket {
	tickets := make([]*entity.OrderTicket, 0, len(payload.Seats))
	for _, seat := range payload.Seats {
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
