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
	seats := make([]*vo.LockedSeat, 0, len(resp.GetSeats()))
	for _, s := range resp.GetSeats() {
		price, err := common.NewFromString(s.GetPrice())
		if err != nil {
			return nil, fmt.Errorf("座位 %d 单价 %q 非法: %w", s.GetSeatId(), s.GetPrice(), err)
		}
		seats = append(seats, &vo.LockedSeat{
			SeatId:           s.GetSeatId(),
			RowNo:            s.GetRowNo(),
			ColNo:            s.GetColNo(),
			Price:            price,
			TicketCategoryId: resp.GetTicketCategoryId(),
		})
	}
	return seats, nil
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
