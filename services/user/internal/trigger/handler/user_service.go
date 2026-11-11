// Package handler 实现 user 服务的 HTTP 业务入口
package handler

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/api"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
)

var _ api.HTTPServer = (*UserService)(nil)

// UserService user 服务的 HTTP 业务实现，注入领域组合接口
type UserService struct {
	userLogic logic.UserLogic // 领域组合逻辑：账号认证 + 账号信息 + 购票人
}

// NewUserService 构造 HTTP 业务实现；领域组合逻辑由 cmd/bootstrap 装配注入
func NewUserService(userLogic logic.UserLogic) *UserService {
	return &UserService{userLogic: userLogic}
}

// Register 用户注册
func (s *UserService) Register(ctx context.Context, req *api.RegisterReq) (*api.RegisterResp, error) {
	UserId, err := s.userLogic.Register(ctx, req.Mobile, req.Name, req.Password)
	if err != nil {
		return nil, err
	}
	return &api.RegisterResp{UserId: UserId}, nil
}

// Login 用户登录
func (s *UserService) Login(ctx context.Context, req *api.LoginReq) (*api.LoginResp, error) {
	result, err := s.userLogic.Login(ctx, req.Mobile, req.Password)
	if err != nil {
		return nil, err
	}
	return &api.LoginResp{UserId: result.UserId, Token: result.Token}, nil
}

// Logout 用户登出：无数据体，仅返回错误
func (s *UserService) Logout(ctx context.Context, req *api.LogoutReq) error {
	return s.userLogic.Logout(ctx, req.Token)
}

// GetUser 查询用户
func (s *UserService) GetUser(ctx context.Context, req *api.GetUserReq) (*api.GetUserResp, error) {
	info, err := s.userLogic.GetUserById(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	return &api.GetUserResp{
		UserId:   info.UserId,
		Name:     info.Name,
		RelName:  info.RelName,
		Mobile:   info.Mobile,
		Gender:   info.Gender,
		IdNumber: info.IdNumber,
		Address:  info.Address,
	}, nil
}

// UpdatePassword 修改登录密码：无数据体，仅返回错误
func (s *UserService) UpdatePassword(ctx context.Context, req *api.UpdatePasswordReq) error {
	return s.userLogic.UpdatePassword(ctx, req.UserId, req.OldPassword, req.NewPassword)
}

// AddTicketUser 新增购票人
func (s *UserService) AddTicketUser(ctx context.Context, req *api.AddTicketUserReq) (*api.AddTicketUserResp, error) {
	ticketUser := &entity.TicketUser{
		UserId:   req.UserId,
		RelName:  req.RelName,
		IdType:   req.IdType,
		IdNumber: req.IdNumber,
	}
	id, err := s.userLogic.Add(ctx, ticketUser)
	if err != nil {
		return nil, err
	}
	return &api.AddTicketUserResp{ID: id}, nil
}

// ListTicketUser 购票人列表
func (s *UserService) ListTicketUser(ctx context.Context, req *api.ListTicketUserReq) (*api.ListTicketUserResp, error) {
	list, err := s.userLogic.List(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	items := make([]*api.TicketUserItem, 0, len(list))
	for _, ticketUser := range list {
		if ticketUser == nil {
			continue
		}
		items = append(items, &api.TicketUserItem{
			ID:       ticketUser.ID,
			UserId:   ticketUser.UserId,
			RelName:  ticketUser.RelName,
			IdType:   ticketUser.IdType,
			IdNumber: ticketUser.IdNumber,
		})
	}
	return &api.ListTicketUserResp{List: items}, nil
}

// DeleteTicketUser 删除购票人
func (s *UserService) DeleteTicketUser(ctx context.Context, req *api.DeleteTicketUserReq) error {
	return s.userLogic.Delete(ctx, req.TicketUserId)
}

// AddWishlist 添加节目收藏
func (s *UserService) AddWishlist(ctx context.Context, req *api.AddWishlistReq) error {
	return s.userLogic.AddWishlist(ctx, &entity.Wishlist{UserId: req.UserId, ProgramId: req.ProgramId})
}

// DeleteWishlist 取消节目收藏
func (s *UserService) DeleteWishlist(ctx context.Context, req *api.DeleteWishlistReq) error {
	return s.userLogic.DeleteWishlist(ctx, req.UserId, req.ProgramId)
}

// ListWishlist 查询收藏节目清单，只返回 programId
func (s *UserService) ListWishlist(ctx context.Context, req *api.ListWishlistReq) (*api.ListWishlistResp, error) {
	if req.Limit <= 0 {
		req.Limit = 20
	}
	req.Limit = min(req.Limit, 50)
	list, err := s.userLogic.ListWishlist(ctx, req.UserId, req.Limit)
	if err != nil {
		return nil, err
	}
	ids := utils.Map(list, func(item *entity.Wishlist) int64 { return item.ProgramId })
	return &api.ListWishlistResp{ProgramIds: ids}, nil
}
