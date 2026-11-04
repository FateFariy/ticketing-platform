// Package logic 承载 user 域的领域服务：注册、登录、登出等账号主体逻辑
package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
)

// UserAuthLogic 账号认证角色：注册、登录、登出
type UserAuthLogic interface {
	// Register 注册用户，密码 bcrypt 散列落库，返回用户 ID；参数为空返回 ErrParamInvalid，手机号重复返回 ErrUserExist
	Register(ctx context.Context, mobile, name, password string) (int64, error)

	// Login 登录，签发 JWT 并写入登录态；手机号不存在与密码错误统一返回 ErrMobileOrPwdInvalid
	Login(ctx context.Context, mobile, password string) (*vo.LoginResult, error)

	// Logout 登出，删除该用户登录态；验签失败返回 ErrTokenInvalid，已过期返回 ErrTokenExpire
	Logout(ctx context.Context, token string) error
}

// UserInfoLogic 账号信息角色：查询对外信息、更新密码
type UserInfoLogic interface {
	// GetUserById 按 ID 查询对外信息（不含密码散列）；不存在返回 ErrUserNotFound
	GetUserById(ctx context.Context, UserId int64) (*entity.User, error)

	// UpdatePassword 校验旧密码后写入新密码；旧密码不匹配返回 ErrUserPwdInvalid 且不写库
	UpdatePassword(ctx context.Context, UserId int64, oldPassword, newPassword string) error
}

// TicketUserLogic 购票人角色：新增、列出、删除及归属有效性校验
type TicketUserLogic interface {
	// Add 新增购票人，返回购票人 ID；证件类型须在 1..6 合法枚举内
	Add(ctx context.Context, ticketUser *entity.TicketUser) (int64, error)

	// List 列出用户名下未删除的购票人
	List(ctx context.Context, UserId int64) ([]*entity.TicketUser, error)

	// Delete 逻辑删除购票人；不存在返回 ErrTicketUserNotFound
	Delete(ctx context.Context, TicketUserId int64) error

	// VerifyTicketUser 校验购票人集合全部归属该用户且有效；空列表返回 ErrParamInvalid，数量不足返回 ErrTicketUserNotFound
	VerifyTicketUser(ctx context.Context, UserId int64, TicketUserIds []int64) error
}

// UserLogic user 域组合接口，聚合三个角色能力
type UserLogic interface {
	UserAuthLogic
	UserInfoLogic
	TicketUserLogic
}
