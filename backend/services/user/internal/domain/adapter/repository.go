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

	// DeleteTicketUserById 按归属用户软删除购票人；记录不存在、已删除或不属于该用户返回 ErrTicketUserNotFound
	DeleteTicketUserById(ctx context.Context, UserId int64, TicketUserId int64) error

	// CountValidTicketUserByIds 统计给定 ID 中归属该 UserId 且未删除的购票人数量
	CountValidTicketUserByIds(ctx context.Context, UserId int64, TicketUserIds []int64) (int64, error)
}

// FavoriteRepository favorite 表的收藏关系仓储端口
type FavoriteRepository interface {
	// InsertFavorite 插入收藏关系；复合主键冲突视为成功，不改写已有记录
	InsertFavorite(ctx context.Context, favorite *entity.Favorite) error

	// ListFavoriteByUserId 按用户分页列出该页收藏关系，按 created_at DESC, program_id DESC 排序
	ListFavoriteByUserId(ctx context.Context, userId int64, page, pageSize int) ([]*entity.Favorite, error)

	// CountFavorite 统计该用户的收藏关系总数，用于空页仍返回真实总数
	CountFavorite(ctx context.Context, userId int64) (int64, error)

	// DeleteFavorite 物理删除收藏关系；影响 0 行视为成功
	DeleteFavorite(ctx context.Context, favorite *entity.Favorite) error

	// CountFavoriteByUserAndProgram 统计给定用户对给定节目的收藏关系数（复合主键下至多为 1）
	CountFavoriteByUserAndProgram(ctx context.Context, userId, programId int64) (int64, error)
}
