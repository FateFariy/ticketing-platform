// Package grpc 实现 user 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/logic"
)

// UserRpcServer 实现 pb.UserServer 接口；目前仅暴露下单前的购票人校验
type UserRpcServer struct {
	pb.UnimplementedUserServer

	ticketUserLogic logic.TicketUserLogic // 购票人角色接口，gRPC 只依赖该最小接口
}

var _ pb.UserServer = (*UserRpcServer)(nil)

// NewUserRpcServer 构造 gRPC handler
func NewUserRpcServer(ticketUserLogic logic.TicketUserLogic) *UserRpcServer {
	return &UserRpcServer{ticketUserLogic: ticketUserLogic}
}

// VerifyTicketUser 校验购票人集合全部归属于该用户且未删除，供下单链路前置调用
// 业务错误一律放进 Resp.Code/Msg 且 error 返回 nil，与 program 服务约定一致：
//   - 购票人 ID 列表为空，或用户 ID 非法（<= 0）→ 1001 参数错误；
//   - 任一购票人不属于该用户、已删除或根本不存在 → 2009 购票人不存在
//
// 领域层已完成去重与 COUNT 比对，此处只做编排与码值透传
func (s *UserRpcServer) VerifyTicketUser(ctx context.Context, req *pb.VerifyTicketUserReq) (*pb.VerifyTicketUserResp, error) {
	var bizErr *common.BizError
	if req.GetUserId() <= 0 || len(req.GetTicketUserIds()) == 0 {
		bizErr = common.ErrInvalidParam
		return &pb.VerifyTicketUserResp{Code: int32(bizErr.Code), Msg: bizErr.Msg}, nil
	}

	if err := s.ticketUserLogic.VerifyTicketUser(ctx, req.GetUserId(), req.GetTicketUserIds()); err != nil {
		bizErr = common.AsBizError(err)
		return &pb.VerifyTicketUserResp{Code: int32(bizErr.Code), Msg: bizErr.Msg}, nil
	}

	return &pb.VerifyTicketUserResp{Code: 0, Msg: "ok"}, nil
}
