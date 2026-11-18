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

// SeatTaskHandler 座位任务处理器，按装配时绑定的库存操作执行一次投递
type SeatTaskHandler struct {
	messageType enum.MsgType
	operate     seatOperate
}

var _ Handler = (*SeatTaskHandler)(nil)

// NewSeatTaskHandler 构造座位任务处理器，非法座位操作在装配期返回错误
func NewSeatTaskHandler(inventory adapter.SeatInventoryClient, operate enum.SeatOperateType) (*SeatTaskHandler, error) {
	messageType, ok := operate.MessageType()
	if !ok {
		return nil, fmt.Errorf("座位操作 %d 非法", operate)
	}
	var fn seatOperate
	switch operate {
	case enum.SeatOperateRelease:
		fn = inventory.ReleaseSeats
	case enum.SeatOperateConfirm:
		fn = inventory.ConfirmSeats
	case enum.SeatOperateRefund:
		fn = inventory.ReclaimSeats
	default:
		return nil, fmt.Errorf("座位操作 %d 未绑定库存方法", operate)
	}
	return &SeatTaskHandler{messageType: messageType, operate: fn}, nil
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
	return h.operate(ctx, detail)
}
