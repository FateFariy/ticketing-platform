package logic

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

// UserInfoLogicImpl 用户信息领域服务实现：查询用户对外信息、校验旧密码后更新密码散列
type UserInfoLogicImpl struct {
	repo adapter.UserRepository
}

// 编译期断言：实现账号信息角色接口
var _ UserInfoLogic = (*UserInfoLogicImpl)(nil)

// NewUserInfoLogicImpl 构造用户信息领域服务实现
func NewUserInfoLogicImpl(repo adapter.UserRepository) *UserInfoLogicImpl {
	return &UserInfoLogicImpl{repo: repo}
}

// GetUserById 按用户 ID 查询对外信息
func (l *UserInfoLogicImpl) GetUserById(ctx context.Context, UserId int64) (*entity.User, error) {
	u, err := l.repo.SelectUserById(ctx, UserId)
	if err != nil {
		if errors.Is(err, errorx.ErrUserNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("查询用户 %d: %w", UserId, err)
	}
	return u, nil
}

// UpdatePassword 校验旧密码散列后写入新密码散列；旧密码不匹配时直接返回 ErrUserPwdInvalid，不写库
func (l *UserInfoLogicImpl) UpdatePassword(ctx context.Context, UserId int64, oldPassword, newPassword string) error {
	u, err := l.repo.SelectUserById(ctx, UserId)
	if err != nil {
		if errors.Is(err, errorx.ErrUserNotFound) {
			return err
		}
		return fmt.Errorf("查询用户 %d: %w", UserId, err)
	}
	if err = bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(oldPassword)); err != nil {
		return errorx.ErrUserPwdInvalid
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("生成用户 %d 密码散列: %w", UserId, err)
	}
	if err = l.repo.UpdateUserPasswordById(ctx, UserId, string(hashed)); err != nil {
		return fmt.Errorf("更新用户 %d 密码: %w", UserId, err)
	}
	return nil
}
