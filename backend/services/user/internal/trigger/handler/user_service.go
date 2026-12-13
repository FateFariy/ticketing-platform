// Package handler 实现 user 服务的 HTTP 业务入口
package handler

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/api"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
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
	return &api.LoginResp{
		UserId:       result.UserId,
		Name:         result.Name,
		AvatarUrl:    result.AvatarUrl,
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
	}, nil
}

// Refresh 凭 refresh token 换发新 access token
func (s *UserService) Refresh(ctx context.Context, req *api.RefreshReq) (*api.RefreshResp, error) {
	accessToken, err := s.userLogic.Refresh(ctx, req.RefreshToken)
	if err != nil {
		return nil, err
	}
	return &api.RefreshResp{
		AccessToken: accessToken,
	}, nil
}

// Logout 用户登出：无数据体，仅返回错误
func (s *UserService) Logout(ctx context.Context, req *api.LogoutReq) error {
	return s.userLogic.Logout(ctx, req.Token)
}

// GetUser 查询当前登录用户信息
func (s *UserService) GetUser(ctx context.Context) (*api.GetUserResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	info, err := s.userLogic.GetUserById(ctx, userId)
	if err != nil {
		return nil, err
	}
	return &api.GetUserResp{
		UserId:    info.UserId,
		Name:      info.Name,
		RelName:   info.RelName,
		Mobile:    info.Mobile,
		Gender:    info.Gender,
		IdNumber:  info.IdNumber,
		Address:   info.Address,
		AvatarUrl: info.AvatarUrl,
	}, nil
}

// UpdatePassword 修改当前登录用户的登录密码：无数据体，仅返回错误
func (s *UserService) UpdatePassword(ctx context.Context, req *api.UpdatePasswordReq) error {
	userId, _ := auth.UserIdFrom(ctx)
	return s.userLogic.UpdatePassword(ctx, userId, req.OldPassword, req.NewPassword)
}

// AddTicketUser 新增购票人，归属固定为当前登录用户，忽略请求体中的任何用户标识
func (s *UserService) AddTicketUser(ctx context.Context, req *api.AddTicketUserReq) (*api.AddTicketUserResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	ticketUser := &entity.TicketUser{
		UserId:   userId,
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

// ListTicketUser 查询当前登录用户名下购票人列表
func (s *UserService) ListTicketUser(ctx context.Context) (*api.ListTicketUserResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	list, err := s.userLogic.List(ctx, userId)
	if err != nil {
		return nil, err
	}
	items := make([]*api.TicketUserItem, 0, len(list))
	for _, ticketUser := range list {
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

// DeleteTicketUser 删除当前登录用户名下的购票人
func (s *UserService) DeleteTicketUser(ctx context.Context, req *api.DeleteTicketUserReq) error {
	userId, _ := auth.UserIdFrom(ctx)
	return s.userLogic.Delete(ctx, userId, req.TicketUserId)
}

// AddWishlist 为当前登录用户添加节目收藏
func (s *UserService) AddWishlist(ctx context.Context, req *api.AddWishlistReq) error {
	userId, _ := auth.UserIdFrom(ctx)
	return s.userLogic.AddWishlist(ctx, &entity.Wishlist{UserId: userId, ProgramId: req.ProgramId})
}

// DeleteWishlist 取消当前登录用户对节目的收藏
func (s *UserService) DeleteWishlist(ctx context.Context, req *api.DeleteWishlistReq) error {
	userId, _ := auth.UserIdFrom(ctx)
	return s.userLogic.DeleteWishlist(ctx, userId, req.ProgramId)
}

// ListWishlist 查询当前登录用户的收藏清单，条目携带节目摘要与节目状态
func (s *UserService) ListWishlist(ctx context.Context, req *api.ListWishlistReq) (*api.ListWishlistResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	items, total, err := s.userLogic.ListWishlist(ctx, userId, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	return &api.ListWishlistResp{
		Items: utils.Map(items, toWishlistItem),
		Total: total,
	}, nil
}

// toWishlistItem 把收藏条目值对象转换为 HTTP 条目
func toWishlistItem(item *vo.WishlistItem) *api.WishlistItem {
	return &api.WishlistItem{
		ProgramId:   item.ProgramId,
		ShelfStatus: int32(item.ShelfStatus),
		Title:       item.Title,
		ImageUrl:    item.ImageUrl,
		City:        item.City,
		Venue:       item.Venue,
		ShowTime:    item.ShowTime,
		MinPrice:    item.MinPrice,
		Genres:      utils.CloneNonNil(item.Genres),
	}
}
