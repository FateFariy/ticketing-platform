package grpc

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// LockSeats 锁定指定座位或随机分配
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
	return &pb.LockSeatsResp{
		Code:             0,
		Msg:              "ok",
		Seats:            toPbSeats(result.Seats),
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
	_, err := s.seatLogic.OperateSeats(ctx, &vo.OperateSeatsInput{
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
		Code: 0,
		Msg:  "ok",
	}, nil
}

// GetLockResult 回查锁座结果三态，业务状态随响应返回而非 gRPC error
func (s *ProgramRpcServer) GetLockResult(ctx context.Context, req *pb.GetLockResultReq) (*pb.GetLockResultResp, error) {
	if req.GetProgramId() <= 0 || req.GetOrderNo() <= 0 || req.GetTicketCategoryId() <= 0 {
		return lockResultError(common.ErrInvalidParam), nil
	}
	result, err := s.seatLogic.GetLockResult(ctx, &vo.GetLockResultInput{
		ProgramId:        req.GetProgramId(),
		OrderNo:          req.GetOrderNo(),
		TicketCategoryId: req.GetTicketCategoryId(),
	})
	if err != nil {
		return lockResultError(err), nil
	}
	return &pb.GetLockResultResp{
		Code:  0,
		Msg:   "ok",
		State: toPbLockResultState(result.State),
		Seats: toPbSeats(result.Seats),
	}, nil
}

// toPbSeats 把领域座位明细映射到 proto 座位信息，空列表返回 []
func toPbSeats(seats []*vo.LockedSeat) []*pb.SeatInfo {
	return utils.Map(seats, func(s *vo.LockedSeat) *pb.SeatInfo {
		return &pb.SeatInfo{
			SeatId: s.SeatId,
			RowNo:  s.RowNo,
			ColNo:  s.ColNo,
			Price:  s.Price.StringFixed(2),
		}
	})
}

// toPbLockResultState 把领域三态映射到 proto 枚举
func toPbLockResultState(state enum.LockResultState) pb.LockResultState {
	switch state {
	case enum.LockResultStatePending:
		return pb.LockResultState_LOCK_RESULT_STATE_PENDING
	case enum.LockResultStateLocked:
		return pb.LockResultState_LOCK_RESULT_STATE_LOCKED
	case enum.LockResultStateFailed:
		return pb.LockResultState_LOCK_RESULT_STATE_FAILED
	default:
		return pb.LockResultState_LOCK_RESULT_STATE_UNSPECIFIED
	}
}

// lockResultError 仿 lockSeatsError，把领域错误归一为回查响应
func lockResultError(err error) *pb.GetLockResultResp {
	code, msg := common.CodeMsg(err)
	return &pb.GetLockResultResp{
		Code:  code,
		Msg:   msg,
		State: pb.LockResultState_LOCK_RESULT_STATE_UNSPECIFIED,
		Seats: []*pb.SeatInfo{},
	}
}

func lockSeatsError(err error) *pb.LockSeatsResp {
	code, msg := common.CodeMsg(err)
	return &pb.LockSeatsResp{Code: code, Msg: msg, Seats: []*pb.SeatInfo{}}
}

func operateSeatsError(err error) *pb.OperateSeatsResp {
	code, msg := common.CodeMsg(err)
	return &pb.OperateSeatsResp{Code: code, Msg: msg}
}
