// Package persistence 实现 user 域仓储端口
package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/persistence/model"
)

// UserRepositoryImpl 基于 GORM 的 UserRepository 实现
type UserRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.UserRepository = (*UserRepositoryImpl)(nil)

// NewUserRepository 构造 user 域仓储
func NewUserRepository(tx *infra.TxManager) *UserRepositoryImpl {
	return &UserRepositoryImpl{TxManager: tx}
}

// InsertUser 插入用户；UserId 为零时生成雪花 ID 并回写；手机号唯一冲突返回 ErrUserExist，其他错误原样包装
func (r *UserRepositoryImpl) InsertUser(ctx context.Context, u *entity.User) error {
	if u.UserId == 0 {
		u.UserId = utils.GetSnowflakeNextID()
	}

	row := model.User{
		UserId:   u.UserId,
		Name:     u.Name,
		RelName:  u.RelName,
		Mobile:   u.Mobile,
		Gender:   u.Gender,
		Password: u.Password,
		IdNumber: u.IdNumber,
		Address:  u.Address,
	}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		if isDuplicateKey(err) {
			return fmt.Errorf("插入用户 %s: %w", u.Mobile, errorx.ErrUserExist)
		}
		return fmt.Errorf("插入用户 %s: %w", u.Mobile, err)
	}
	return nil
}

// SelectUserById 按 ID 查询用户；不存在返回 ErrUserNotFound
func (r *UserRepositoryImpl) SelectUserById(ctx context.Context, UserId int64) (*entity.User, error) {
	var u entity.User
	err := r.DBWithContext(ctx).Model(&model.User{}).
		Where("user_id = ?", UserId).
		First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询用户 %d: %w", UserId, errorx.ErrUserNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("查询用户 %d: %w", UserId, err)
	}
	return &u, nil
}

// SelectUserByMobile 按手机号查询用户；不存在返回 ErrUserNotFound
func (r *UserRepositoryImpl) SelectUserByMobile(ctx context.Context, mobile string) (*entity.User, error) {
	var u entity.User
	err := r.DBWithContext(ctx).Model(&model.User{}).
		Where("mobile = ?", mobile).
		First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询用户（手机号 %s）: %w", mobile, errorx.ErrUserNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("查询用户（手机号 %s）: %w", mobile, err)
	}
	return &u, nil
}

// UpdateUserPasswordById 按 ID 更新密码散列；影响行数为 0 返回 ErrUserNotFound
func (r *UserRepositoryImpl) UpdateUserPasswordById(ctx context.Context, UserId int64, password string) error {
	result := r.DBWithContext(ctx).Model(&model.User{}).
		Where("user_id = ?", UserId).
		Update("password", password)
	if result.Error != nil {
		return fmt.Errorf("更新用户 %d 密码: %w", UserId, result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("更新用户 %d 密码: %w", UserId, errorx.ErrUserNotFound)
	}
	return nil
}

// InsertTicketUser 插入购票人；ID 为零时由 model 的 BeforeCreate 生成雪花并回写
func (r *UserRepositoryImpl) InsertTicketUser(ctx context.Context, tu *entity.TicketUser) error {
	row := model.TicketUser{
		Model:    common.Model{ID: tu.ID},
		UserId:   tu.UserId,
		RelName:  tu.RelName,
		IdType:   tu.IdType,
		IdNumber: tu.IdNumber,
	}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("插入购票人（用户 %d）: %w", tu.UserId, err)
	}
	tu.ID = row.ID
	return nil
}

// SelectTicketUsersByUserId 列出用户名下购票人，按 id 升序；空结果返回空切片
func (r *UserRepositoryImpl) SelectTicketUsersByUserId(ctx context.Context, UserId int64) ([]*entity.TicketUser, error) {
	var list []*entity.TicketUser
	if err := r.DBWithContext(ctx).Model(&model.TicketUser{}).
		Where("user_id = ?", UserId).
		Order("id").
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询购票人（用户 %d）: %w", UserId, err)
	}
	return list, nil
}

// DeleteTicketUserById 按归属用户软删除购票人：归属条件与未删除条件一并进入 WHERE，
// 影响行数为 0（不存在、已删除或不属于该用户）统一返回 ErrTicketUserNotFound
func (r *UserRepositoryImpl) DeleteTicketUserById(ctx context.Context, UserId int64, TicketUserId int64) error {
	result := r.DBWithContext(ctx).
		Where("id = ? AND user_id = ?", TicketUserId, UserId).
		Delete(&model.TicketUser{})
	if result.Error != nil {
		return fmt.Errorf("删除购票人 %d（用户 %d）: %w", TicketUserId, UserId, result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("删除购票人 %d（用户 %d）: %w", TicketUserId, UserId, errorx.ErrTicketUserNotFound)
	}
	return nil
}

// CountValidTicketUserByIds 统计给定 ID 中归属该 UserId 的购票人数量；ids 为空返回 0
func (r *UserRepositoryImpl) CountValidTicketUserByIds(ctx context.Context, UserId int64, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var cnt int64
	if err := r.DBWithContext(ctx).
		Model(&model.TicketUser{}).
		Where("user_id = ? AND id IN ?", UserId, ids).
		Count(&cnt).Error; err != nil {
		return 0, fmt.Errorf("统计购票人（用户 %d）: %w", UserId, err)
	}
	return cnt, nil
}

// isDuplicateKey 判定是否为唯一索引冲突：覆盖 MySQL 错误码 1062 与 gorm.ErrDuplicatedKey
func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return true
	}
	return errors.Is(err, gorm.ErrDuplicatedKey)
}
