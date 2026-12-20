// Package persistence 实现 assistant 域仓储端口
package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence/model"
)

// ConversationRepositoryImpl 基于 GORM 的 ConversationRepository 实现
type ConversationRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.ConversationRepository = (*ConversationRepositoryImpl)(nil)

// NewConversationRepository 构造会话仓储，tx 为已初始化的数据库事务管理器
func NewConversationRepository(tx *infra.TxManager) *ConversationRepositoryImpl {
	return &ConversationRepositoryImpl{TxManager: tx}
}

// SelectConversationById 按会话 ID 与用户 ID 查询会话；归属不符或不存在直接返回 ErrRunNotFound
func (r *ConversationRepositoryImpl) SelectConversationById(ctx context.Context, conversationId string, userId int64) (*entity.Conversation, error) {
	var conversation entity.Conversation
	err := r.DBWithContext(ctx).Model(&model.Conversation{}).
		Where("conversation_id = ? AND user_id = ?", conversationId, userId).
		Take(&conversation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorx.ErrRunNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询会话 %s: %w", conversationId, err)
	}
	return &conversation, nil
}

// UpsertConversation 插入会话；唯一键冲突时不做任何改动，避免覆盖既有执行权
func (r *ConversationRepositoryImpl) UpsertConversation(ctx context.Context, s *entity.Conversation) error {
	row := model.Conversation{
		ConversationId: s.ConversationId,
		UserId:         s.UserId,
	}
	if err := r.DBWithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row).Error; err != nil {
		return fmt.Errorf("写入会话 %s: %w", s.ConversationId, err)
	}
	return nil
}

// ListConversationsByUser 按用户列举会话：按会话更新时间倒序，只取列表所需列
func (r *ConversationRepositoryImpl) ListConversationsByUser(ctx context.Context, userId int64, limit int) ([]*entity.Conversation, error) {
	list := make([]*entity.Conversation, 0)
	if limit <= 0 {
		return list, nil
	}
	err := r.DBWithContext(ctx).Model(&model.Conversation{}).
		Select("conversation_id", "title", "updated_at").
		Where("user_id = ?", userId).
		Order("updated_at DESC").Limit(limit).Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("查询用户 %d 会话列表: %w", userId, err)
	}
	return list, nil
}

// UpdateConversationTitle 仅在标题为空时写入首条提问生成的标题，返回受影响行数
func (r *ConversationRepositoryImpl) UpdateConversationTitle(ctx context.Context, conversationId, title string) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.Conversation{}).
		Where("conversation_id = ? AND title = ?", conversationId, "").
		Update("title", title)
	if result.Error != nil {
		return 0, fmt.Errorf("更新会话 %s 标题: %w", conversationId, result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateConversationClaim 以单条条件更新抢占执行权，比较基准取调用方传入的 ClaimedAt，返回受影响行数
func (r *ConversationRepositoryImpl) UpdateConversationClaim(ctx context.Context, s *entity.Conversation) (int64, error) {
	if s.ClaimedBy == nil || s.ClaimedAt == nil || s.ClaimExpireAt == nil {
		return 0, fmt.Errorf("抢占会话 %s: 持有者与抢占时间不能为空", s.ConversationId)
	}
	result := r.DBWithContext(ctx).
		Where("conversation_id = ? AND (claimed_by IS NULL OR claim_expire_at < ?)", s.ConversationId, *s.ClaimedAt).
		Updates(&model.Conversation{
			ClaimedBy:     s.ClaimedBy,
			ClaimedAt:     s.ClaimedAt,
			ClaimExpireAt: s.ClaimExpireAt,
		})
	if result.Error != nil {
		return 0, fmt.Errorf("抢占会话 %s: %w", s.ConversationId, result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateConversationLease 续租：仅当会话仍由 owner 持有时延长租约，返回受影响行数
func (r *ConversationRepositoryImpl) UpdateConversationLease(ctx context.Context, conversationId, owner string, leaseExpireAt time.Time) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.Conversation{}).
		Where("conversation_id = ? AND claimed_by = ?", conversationId, owner).
		Update("claim_expire_at", leaseExpireAt)
	if result.Error != nil {
		return 0, fmt.Errorf("续租会话 %s: %w", conversationId, result.Error)
	}
	return result.RowsAffected, nil
}

// DeleteConversationClaim 释放执行权：仅当会话仍由 owner 持有时清空执行权字段，返回受影响行数
func (r *ConversationRepositoryImpl) DeleteConversationClaim(ctx context.Context, conversationId, owner string) (int64, error) {
	result := r.DBWithContext(ctx).
		Where("conversation_id = ? AND claimed_by = ?", conversationId, owner).
		Select("claimed_by", "claimed_at", "claim_expire_at").
		Updates(&model.Conversation{})
	if result.Error != nil {
		return 0, fmt.Errorf("释放会话 %s 执行权: %w", conversationId, result.Error)
	}
	return result.RowsAffected, nil
}
