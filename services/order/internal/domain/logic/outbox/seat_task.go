package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// seatOperate 座位库存操作函数，由处理器在装配期绑定
type seatOperate func(ctx context.Context, detail *aggregate.OrderDetail) error

// SeatTaskHandler 座位任务处理器，按装配时绑定的库存操作执行一次投递；释放与回补附带限购扣减
type SeatTaskHandler struct {
	messageType  enum.MsgType
	operate      seatOperate
	limitCounter adapter.LimitCounter
}

var _ Handler = (*SeatTaskHandler)(nil)

// NewSeatReleaseTaskHandler 构造释放座位任务处理器
func NewSeatReleaseTaskHandler(inventory adapter.SeatInventoryClient,
	limitCounter adapter.LimitCounter) *SeatTaskHandler {
	return &SeatTaskHandler{messageType: enum.MsgTypeSeatRelease, operate: inventory.ReleaseSeats,
		limitCounter: limitCounter}
}

// NewSeatConfirmTaskHandler 构造确认座位任务处理器
func NewSeatConfirmTaskHandler(inventory adapter.SeatInventoryClient) *SeatTaskHandler {
	return &SeatTaskHandler{messageType: enum.MsgTypeSeatConfirm, operate: inventory.ConfirmSeats}
}

// NewSeatReclaimTaskHandler 构造回补座位任务处理器
func NewSeatReclaimTaskHandler(inventory adapter.SeatInventoryClient,
	limitCounter adapter.LimitCounter) *SeatTaskHandler {
	return &SeatTaskHandler{messageType: enum.MsgTypeSeatReclaim, operate: inventory.ReclaimSeats,
		limitCounter: limitCounter}
}

// MessageType 返回本处理器负责的座位任务消息类型
func (h *SeatTaskHandler) MessageType() enum.MsgType { return h.messageType }

// Handle 从 payload 还原订单聚合并调用绑定的库存操作
func (h *SeatTaskHandler) Handle(ctx context.Context, message *entity.OutboxMessage) error {
	var payload vo.SeatTaskPayload
	if err := json.Unmarshal(message.Payload, &payload); err != nil {
		return fmt.Errorf("%w: 座位任务 %s payload 解析失败: %v", ErrUnrecoverable, message.MessageId, err)
	}
	detail := &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo:          payload.OrderNo,
			UserId:           payload.UserId,
			ProgramId:        payload.ProgramId,
			TicketCategoryId: payload.TicketCategoryId,
		},
		Tickets: utils.Map(payload.SeatIds, func(seatId int64) *entity.OrderTicket {
			return &entity.OrderTicket{
				OrderNo:          payload.OrderNo,
				ProgramId:        payload.ProgramId,
				TicketCategoryId: payload.TicketCategoryId,
				SeatId:           seatId,
			}
		}),
	}
	if err := h.operate(ctx, detail); err != nil {
		return err
	}
	if h.limitCounter != nil {
		if err := h.limitCounter.Release(ctx, payload.UserId, payload.ProgramId,
			payload.OrderNo, int64(len(payload.SeatIds))); err != nil {
			return fmt.Errorf("扣减限购计数 %d: %w", payload.OrderNo, err)
		}
	}
	return nil
}
