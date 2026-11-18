package grpc

import (
	"context"
	"strconv"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// LockSeats 锁定指定座位或自动分配连座
func (s *ProgramRpcServer) LockSeats(ctx context.Context, req *pb.LockSeatsReq) (*pb.LockSeatsResp, error) {
	if req.GetProgramId() <= 0 || req.GetTicketCategoryId() <= 0 || req.GetCount() <= 0 {
		return lockSeatsError(common.ErrInvalidParam), nil
	}
	price, err := common.NewFromString(req.GetPrice())
	if err != nil {
		return lockSeatsError(common.ErrInvalidParam), nil
	}
	result, err := s.seatLogic.LockSeats(ctx, &vo.LockSeatsInput{
		ProgramId:        req.GetProgramId(),
		TicketCategoryId: req.GetTicketCategoryId(),
		Type:             enum.SeatSelectType(req.GetType()),
		SeatIds:          req.GetSeatIds(),
		Count:            req.GetCount(),
		Price:            price,
		UserId:           req.GetUserId(),
		Identifier:       req.GetIdentifier(),
	})
	if err != nil {
		return lockSeatsError(err), nil
	}
	seats := make([]*pb.SeatInfo, 0, len(result.Seats))
	for _, seat := range result.Seats {
		seats = append(seats, &pb.SeatInfo{
			SeatId: seat.SeatId,
			RowNo:  seat.RowNo,
			ColNo:  seat.ColNo,
			Price:  seat.Price.StringFixed(2),
		})
	}
	return &pb.LockSeatsResp{
		Code:             0,
		Msg:              "ok",
		Seats:            seats,
		BeforeRemain:     strconv.FormatInt(result.BeforeRemain, 10),
		AfterRemain:      strconv.FormatInt(result.AfterRemain, 10),
		TicketCategoryId: req.GetTicketCategoryId(),
	}, nil
}

// OperateSeats 释放或确认座位
func (s *ProgramRpcServer) OperateSeats(ctx context.Context, req *pb.OperateSeatsReq) (*pb.OperateSeatsResp, error) {
	categorySeats := req.GetCategorySeats()
	if req.GetProgramId() <= 0 || req.GetOrderNo() <= 0 || len(categorySeats) != 1 || categorySeats[0] == nil {
		return operateSeatsError(common.ErrInvalidParam), nil
	}
	category := categorySeats[0]
	// 释放支持按订单标识定位：SeatIds 为空时由库存侧从订单索引取出
	if len(category.GetSeatIds()) == 0 && enum.SeatOperateType(req.GetStatus()) != enum.SeatOperateRelease {
		return operateSeatsError(common.ErrInvalidParam), nil
	}
	result, err := s.seatLogic.OperateSeats(ctx, &vo.OperateSeatsInput{
		ProgramId:        req.GetProgramId(),
		TicketCategoryId: category.GetTicketCategoryId(),
		OrderNo:          req.GetOrderNo(),
		UserId:           req.GetUserId(),
		Status:           enum.SeatOperateType(req.GetStatus()),
		SeatIds:          category.GetSeatIds(),
	})
	if err != nil {
		return operateSeatsError(err), nil
	}
	return &pb.OperateSeatsResp{
		Code:         0,
		Msg:          "ok",
		BeforeRemain: strconv.FormatInt(result.BeforeRemain, 10),
		AfterRemain:  strconv.FormatInt(result.AfterRemain, 10),
	}, nil
}

func lockSeatsError(err error) *pb.LockSeatsResp {
	code, msg := common.CodeMsg(err)
	return &pb.LockSeatsResp{Code: code, Msg: msg, Seats: []*pb.SeatInfo{}}
}

func operateSeatsError(err error) *pb.OperateSeatsResp {
	code, msg := common.CodeMsg(err)
	return &pb.OperateSeatsResp{Code: code, Msg: msg}
}
