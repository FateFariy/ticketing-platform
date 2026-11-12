package persistence

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence/model"
)

// ConversationTurnRepositoryImpl 基于 GORM 的 ConversationTurnRepository 实现
type ConversationTurnRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.ConversationTurnRepository = (*ConversationTurnRepositoryImpl)(nil)

// NewConversationTurnRepository 构造会话轮次仓储，tx 为已初始化的数据库事务管理器
func NewConversationTurnRepository(tx *infra.TxManager) *ConversationTurnRepositoryImpl {
	return &ConversationTurnRepositoryImpl{TxManager: tx}
}

// InsertTurn 写入一轮问答，answer 留空等待成功收口补写
func (r *ConversationTurnRepositoryImpl) InsertTurn(ctx context.Context, turn *entity.ConversationTurn) error {
	row := model.ConversationTurn{
		TurnId:         turn.TurnId,
		ConversationId: turn.ConversationId,
		Question:       turn.Question,
		Answer:         turn.Answer,
	}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("写入会话 %s 轮次 %s: %w", turn.ConversationId, turn.TurnId, err)
	}
	return nil
}

// UpdateTurnAnswer 按轮次 ID 与会话 ID 补写助手回答
func (r *ConversationTurnRepositoryImpl) UpdateTurnAnswer(ctx context.Context, conversationId, turnId, answer string) error {
	err := r.DBWithContext(ctx).Model(&model.ConversationTurn{}).
		Where("turn_id = ? AND conversation_id = ?", turnId, conversationId).
		Update("answer", answer).Error
	if err != nil {
		return fmt.Errorf("补写会话 %s 轮次 %s 回答: %w", conversationId, turnId, err)
	}
	return nil
}

// ListTurnByConversation 按会话归属列出最近轮次，按 created_at 倒序返回；limit 原样透传
// 归属校验经 conversation 表的 EXISTS 子查询完成，会话不存在或不属于该用户时结果为空
func (r *ConversationTurnRepositoryImpl) ListTurnByConversation(ctx context.Context, userId, conversationId string, limit int) ([]*entity.ConversationTurn, error) {
	turns := make([]*entity.ConversationTurn, 0)
	err := r.DBWithContext(ctx).Model(&model.ConversationTurn{}).
		Where("conversation_id = ?", conversationId).
		Where("EXISTS (SELECT 1 FROM conversation WHERE conversation.conversation_id = conversation_turn.conversation_id AND conversation.user_id = ? AND conversation.deleted = 0)", userId).
		Order("created_at DESC").
		Limit(limit).
		Find(&turns).Error
	if err != nil {
		return nil, fmt.Errorf("查询会话 %s 的轮次列表: %w", conversationId, err)
	}
	return turns, nil
}
