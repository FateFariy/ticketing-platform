// Package rpc 提供订单域出站 gRPC 适配
package rpc

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// ProgramClientImpl 通过同一个 program gRPC 连接承载节目查询与座位库存出站
type ProgramClientImpl struct {
	client pb.ProgramClient
}

var (
	_ adapter.ProgramQueryClient  = (*ProgramClientImpl)(nil)
	_ adapter.SeatInventoryClient = (*ProgramClientImpl)(nil)
)

// NewProgramClient 构造节目客户端
func NewProgramClient(client pb.ProgramClient) *ProgramClientImpl {
	return &ProgramClientImpl{client: client}
}

// NewProgramClientFromConn 从出站连接构造节目客户端，供 bootstrap 使用
func NewProgramClientFromConn(conn *grpc.ClientConn) *ProgramClientImpl {
	return NewProgramClient(pb.NewProgramClient(conn))
}

// errProgramDetailEmpty 下游返回成功但节目详情为空，视同节目不存在，供缓存层写负缓存
var errProgramDetailEmpty = errors.New("节目详情为空")

// LimitPerUser 读取节目级限购阈值，节目不存在时透传下游业务错误
func (c *ProgramClientImpl) LimitPerUser(ctx context.Context, programId int64) (int64, error) {
	resp, err := c.client.GetProgramDetail(ctx, &pb.GetProgramDetailReq{ProgramId: programId})
	if err != nil {
		return 0, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return 0, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	if resp.GetProgram() == nil {
		return 0, fmt.Errorf("%w: 节目 %d", errProgramDetailEmpty, programId)
	}
	return int64(resp.GetProgram().GetLimitPerUser()), nil
}

// ListPrograms 按 ID 批量取节目展示摘要，pb 响应映射为领域视图
func (c *ProgramClientImpl) ListPrograms(ctx context.Context, programIds []int64) ([]*vo.ProgramBrief, error) {
	resp, err := c.client.ListPrograms(ctx, &pb.ListProgramsReq{ProgramIds: programIds})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	return utils.Map(resp.GetPrograms(), func(p *pb.ProgramSummary) *vo.ProgramBrief {
		return &vo.ProgramBrief{
			ProgramId: p.GetProgramId(),
			Title:     p.GetTitle(),
			ImageUrl:  p.GetImageUrl(),
			Venue:     p.GetVenue(),
			City:      p.GetCity(),
			ShowTime:  p.GetShowTime(),
			Categories: utils.Map(p.GetCategories(), func(c *pb.ProgramCategorySummary) *vo.CategoryBrief {
				return &vo.CategoryBrief{
					TicketCategoryId: c.GetTicketCategoryId(),
					Name:             c.GetName(),
				}
			}),
		}
	}), nil
}

// LockSeats 锁座并把响应座位映射为领域值对象
func (c *ProgramClientImpl) LockSeats(ctx context.Context, sel *vo.SeatSelection) ([]*vo.LockedSeat, error) {
	resp, err := c.client.LockSeats(ctx, &pb.LockSeatsReq{
		ProgramId:        sel.ProgramId,
		TicketCategoryId: sel.TicketCategoryId,
		Type:             int32(sel.Type),
		SeatIds:          sel.SeatIds,
		Count:            sel.Count,
		Price:            sel.Price.StringFixed(2),
		UserId:           sel.UserId,
		Identifier:       strconv.FormatInt(sel.OrderNo, 10),
	})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	seats := utils.Map(resp.GetSeats(), func(s *pb.SeatInfo) *vo.LockedSeat {
		return &vo.LockedSeat{
			SeatId:           s.GetSeatId(),
			RowNo:            s.GetRowNo(),
			ColNo:            s.GetColNo(),
			Price:            sel.Price,
			TicketCategoryId: resp.GetTicketCategoryId(),
		}
	})
	return seats, nil
}

// GetLockResult 回查 program 侧锁座结果三态，locked 时映射座位明细
func (c *ProgramClientImpl) GetLockResult(ctx context.Context, programId, orderNo, ticketCategoryId int64) (enum.LockResultState, []*vo.LockedSeat, error) {
	resp, err := c.client.GetLockResult(ctx, &pb.GetLockResultReq{
		ProgramId:        programId,
		OrderNo:          orderNo,
		TicketCategoryId: ticketCategoryId,
	})
	if err != nil {
		return enum.LockResultStatePending, nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return enum.LockResultStatePending, nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	state, err := mapLockResultState(resp.GetState())
	if err != nil {
		return enum.LockResultStatePending, nil, fmt.Errorf("订单 %d 锁座结果回查: %w", orderNo, err)
	}
	seats := make([]*vo.LockedSeat, 0, len(resp.GetSeats()))
	for _, seat := range resp.GetSeats() {
		price, _ := common.NewFromString(seat.GetPrice())
		seats = append(seats, &vo.LockedSeat{
			SeatId:           seat.GetSeatId(),
			RowNo:            seat.GetRowNo(),
			ColNo:            seat.GetColNo(),
			Price:            price,
			TicketCategoryId: ticketCategoryId,
		})
	}
	return state, seats, nil
}

// ReleaseSeats 取消订单时释放座位
func (c *ProgramClientImpl) ReleaseSeats(ctx context.Context, order *aggregate.OrderDetail) error {
	return c.operate(ctx, order, enum.SeatOperateRelease)
}

// ConfirmSeats 支付成功时确认座位
func (c *ProgramClientImpl) ConfirmSeats(ctx context.Context, order *aggregate.OrderDetail) error {
	return c.operate(ctx, order, enum.SeatOperateConfirm)
}

// ReclaimSeats 退款成功后回补已售座位
func (c *ProgramClientImpl) ReclaimSeats(ctx context.Context, order *aggregate.OrderDetail) error {
	return c.operate(ctx, order, enum.SeatOperateRefund)
}

func (c *ProgramClientImpl) operate(ctx context.Context, order *aggregate.OrderDetail, status enum.SeatOperateType) error {
	resp, err := c.client.OperateSeats(ctx, &pb.OperateSeatsReq{
		ProgramId: order.Order.ProgramId,
		OrderNo:   order.Order.OrderNo,
		UserId:    order.Order.UserId,
		Status:    int32(status),
		CategorySeats: []*pb.CategorySeats{{
			TicketCategoryId: order.Order.TicketCategoryId,
			SeatIds:          utils.Map(order.Tickets, func(u *entity.OrderTicket) int64 { return u.SeatId }),
		}},
	})
	if err != nil {
		return common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	return nil
}

// mapLockResultState 把 pb 三态映射为领域枚举，未指定状态按异常上抛
func mapLockResultState(state pb.LockResultState) (enum.LockResultState, error) {
	switch state {
	case pb.LockResultState_LOCK_RESULT_STATE_PENDING:
		return enum.LockResultStatePending, nil
	case pb.LockResultState_LOCK_RESULT_STATE_LOCKED:
		return enum.LockResultStateLocked, nil
	case pb.LockResultState_LOCK_RESULT_STATE_FAILED:
		return enum.LockResultStateFailed, nil
	default:
		return enum.LockResultStatePending, fmt.Errorf("未识别的锁座结果 %d", state)
	}
}
