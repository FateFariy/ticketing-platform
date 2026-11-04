package logic

import (
	"context"
	"errors"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

// TicketUserLogicImpl 购票人领域用例实现：新增、列出、删除，以及下单前的归属与有效性校验
type TicketUserLogicImpl struct {
	repo adapter.UserRepository
}

// 编译期断言：实现购票人角色接口
var _ TicketUserLogic = (*TicketUserLogicImpl)(nil)

// NewTicketUserLogicImpl 构造购票人领域服务实现；repo 由 cmd/bootstrap 装配注入
func NewTicketUserLogicImpl(repo adapter.UserRepository) *TicketUserLogicImpl {
	return &TicketUserLogicImpl{repo: repo}
}

// Add 新增购票人并返回仓储生成的购票人 ID；证件类型必须在 1..6 合法枚举内
func (l *TicketUserLogicImpl) Add(ctx context.Context, ticketUser *entity.TicketUser) (int64, error) {
	ticketUser.ID = utils.DefaultIfZero(ticketUser.ID, utils.GetSnowflakeNextID())
	if err := l.repo.InsertTicketUser(ctx, ticketUser); err != nil {
		return 0, fmt.Errorf("新增购票人（用户 %d）: %w", ticketUser.UserId, err)
	}
	return ticketUser.ID, nil
}

// List 列出某用户名下未删除的购票人
func (l *TicketUserLogicImpl) List(ctx context.Context, UserId int64) ([]*entity.TicketUser, error) {
	list, err := l.repo.SelectTicketUsersByUserId(ctx, UserId)
	if err != nil {
		return nil, fmt.Errorf("查询购票人列表（用户 %d）: %w", UserId, err)
	}
	return list, nil
}

// Delete 逻辑删除购票人；记录不存在时原样透传 ErrTicketUserNotFound
func (l *TicketUserLogicImpl) Delete(ctx context.Context, TicketUserId int64) error {
	if err := l.repo.DeleteTicketUserById(ctx, TicketUserId); err != nil {
		if errors.Is(err, errorx.ErrTicketUserNotFound) {
			return err
		}
		return fmt.Errorf("删除购票人 %d: %w", TicketUserId, err)
	}
	return nil
}

// VerifyTicketUser 校验购票人集合全部归属于该用户且有效；任一无效返回 ErrTicketUserNotFound
// 调用方可能重复传入同一 ID，先去重再与仓储统计数量比较，避免误判
func (l *TicketUserLogicImpl) VerifyTicketUser(ctx context.Context, UserId int64, TicketUserIds []int64) error {
	ids := utils.Distinct(TicketUserIds, func(t int64) int64 { return t })
	count, err := l.repo.CountValidTicketUserByIds(ctx, UserId, ids)
	if err != nil {
		return fmt.Errorf("校验购票人归属（用户 %d）: %w", UserId, err)
	}
	if count != int64(len(ids)) {
		return errorx.ErrTicketUserNotFound
	}
	return nil
}
