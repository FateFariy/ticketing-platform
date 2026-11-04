// Package adapter 定义 user 域的领域端口（仓储接口）
package adapter

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
)

// UserRepository user 域（user / ticket_user 两表）的仓储端口
type UserRepository interface {
	// InsertUser 插入用户；手机号唯一冲突返回 ErrUserExist
	InsertUser(ctx context.Context, user *entity.User) error

	// SelectUserById 按 ID 查询未删除用户；不存在返回 ErrUserNotFound
	SelectUserById(ctx context.Context, UserId int64) (*entity.User, error)

	// SelectUserByMobile 按手机号查询未删除用户；不存在返回 ErrUserNotFound
	SelectUserByMobile(ctx context.Context, mobile string) (*entity.User, error)

	// UpdateUserPasswordById 按 ID 更新密码散列；影响行数为 0 返回 ErrUserNotFound
	UpdateUserPasswordById(ctx context.Context, UserId int64, password string) error

	// InsertTicketUser 插入购票人；ID 由公共模型 BeforeCreate 生成雪花
	InsertTicketUser(ctx context.Context, ticketUser *entity.TicketUser) error

	// SelectTicketUsersByUserId 列出用户名下未删除的购票人，按 id 升序
	SelectTicketUsersByUserId(ctx context.Context, UserId int64) ([]*entity.TicketUser, error)

	// DeleteTicketUserById 软删除购票人；不存在返回 ErrTicketUserNotFound
	DeleteTicketUserById(ctx context.Context, TicketUserId int64) error

	// CountValidTicketUserByIds 统计给定 ID 中归属该 UserId 且未删除的购票人数量
	CountValidTicketUserByIds(ctx context.Context, UserId int64, TicketUserIds []int64) (int64, error)
}
