// Package grpc 实现 user 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/logic"
)

// UserRpcServer 实现 pb.UserServer 接口；暴露下单前的购票人校验与只读收藏清单
type UserRpcServer struct {
	pb.UnimplementedUserServer

	ticketUserLogic logic.TicketUserLogic // 购票人角色接口，gRPC 只依赖该最小接口
	favoriteLogic   logic.FavoriteLogic   // 收藏角色接口
}

var _ pb.UserServer = (*UserRpcServer)(nil)

// NewUserRpcServer 构造 gRPC handler；两个角色由同一个组合领域服务提供
func NewUserRpcServer(userLogic logic.UserLogic) *UserRpcServer {
	return &UserRpcServer{
		ticketUserLogic: userLogic,
		favoriteLogic:   userLogic,
	}
}

// VerifyTicketUser 校验购票人集合全部归属于该用户且未删除，供下单链路前置调用
// 业务错误一律放进 Resp.Code/Msg 且 error 返回 nil，与 program 服务约定一致：
//   - 购票人 ID 列表为空，或用户 ID 非法（<= 0）→ 1001 参数错误；
//   - 任一购票人不属于该用户、已删除或根本不存在 → 2009 购票人不存在
//
// 领域层已完成去重与 COUNT 比对，此处只做编排与码值透传
func (s *UserRpcServer) VerifyTicketUser(ctx context.Context, req *pb.VerifyTicketUserReq) (*pb.VerifyTicketUserResp, error) {
	if req.GetUserId() <= 0 || len(req.GetTicketUserIds()) == 0 {
		return verifyError(common.ErrInvalidParam), nil
	}

	if err := s.ticketUserLogic.VerifyTicketUser(ctx, req.GetUserId(), req.GetTicketUserIds()); err != nil {
		return verifyError(err), nil
	}

	return &pb.VerifyTicketUserResp{Code: 0, Msg: "ok"}, nil
}

// ListFavorite 只读返回该用户的节目 ID 与总数：不补齐节目摘要，摘要由调用方按需向 program 获取
func (s *UserRpcServer) ListFavorite(ctx context.Context, req *pb.ListFavoriteReq) (*pb.ListFavoriteResp, error) {
	if req.GetUserId() <= 0 {
		return favoriteError(common.ErrInvalidParam), nil
	}

	programIds, err := s.favoriteLogic.ListFavoriteProgramIds(ctx, req.GetUserId(), int(req.GetLimit()))
	if err != nil {
		return favoriteError(err), nil
	}
	return &pb.ListFavoriteResp{Code: 0, Msg: "ok", ProgramIds: programIds}, nil
}

// IsFavorite 单点查询某用户是否已收藏某节目，供节目详情补齐收藏状态；入参非法返回 1001
func (s *UserRpcServer) IsFavorite(ctx context.Context, req *pb.IsFavoriteReq) (*pb.IsFavoriteResp, error) {
	if req.GetUserId() <= 0 || req.GetProgramId() <= 0 {
		return isFavoriteError(common.ErrInvalidParam), nil
	}

	isFavorite, err := s.favoriteLogic.IsFavorite(ctx, req.GetUserId(), req.GetProgramId())
	if err != nil {
		return isFavoriteError(err), nil
	}
	return &pb.IsFavoriteResp{Code: 0, Msg: "ok", IsFavorite: isFavorite}, nil
}

// isFavoriteError 把领域错误归一为单点收藏状态响应
func isFavoriteError(err error) *pb.IsFavoriteResp {
	code, msg := common.CodeMsg(err)
	return &pb.IsFavoriteResp{Code: code, Msg: msg}
}

// verifyError 把领域错误归一为校验响应
func verifyError(err error) *pb.VerifyTicketUserResp {
	code, msg := common.CodeMsg(err)
	return &pb.VerifyTicketUserResp{Code: code, Msg: msg}
}

// favoriteError 把领域错误归一为收藏清单响应
func favoriteError(err error) *pb.ListFavoriteResp {
	code, msg := common.CodeMsg(err)
	return &pb.ListFavoriteResp{Code: code, Msg: msg}
}
