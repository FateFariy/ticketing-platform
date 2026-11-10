package persistence

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence/model"
)

// ConversationMessageRepositoryImpl 基于 GORM 的 ConversationMessageRepository 实现
type ConversationMessageRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.ConversationMessageRepository = (*ConversationMessageRepositoryImpl)(nil)

// NewConversationMessageRepository 构造会话消息仓储，tx 为已初始化的数据库事务管理器
func NewConversationMessageRepository(tx *infra.TxManager) *ConversationMessageRepositoryImpl {
	return &ConversationMessageRepositoryImpl{TxManager: tx}
}

// SelectNextMessageSeq 取会话内最大序号加一，空会话返回 1
func (r *ConversationMessageRepositoryImpl) SelectNextMessageSeq(ctx context.Context, conversationId string) (int64, error) {
	var maxSeq int64
	err := r.DBWithContext(ctx).Model(&model.ConversationMessage{}).
		Where("conversation_id = ?", conversationId).
		Select("COALESCE(MAX(seq), 0)").Scan(&maxSeq).Error
	if err != nil {
		return 0, fmt.Errorf("查询会话 %s 最大消息序号: %w", conversationId, err)
	}
	return maxSeq + 1, nil
}

// InsertMessage 写入一条会话消息
func (r *ConversationMessageRepositoryImpl) InsertMessage(ctx context.Context, message *entity.ConversationMessage) error {
	row := model.ConversationMessage{
		MessageId:      message.MessageId,
		ConversationId: message.ConversationId,
		Role:           message.Role,
		Content:        message.Content,
		Seq:            message.Seq,
	}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("写入会话 %s 第 %d 条消息: %w", message.ConversationId, message.Seq, err)
	}
	return nil
}

// ListMessageByConversation 按会话归属列出最近消息，按 seq 倒序返回；limit <= 0 时返回空切片
// 归属校验经 conversation 表的 EXISTS 子查询完成，会话不存在或不属于该用户时结果为空
func (r *ConversationMessageRepositoryImpl) ListMessageByConversation(ctx context.Context, userId, conversationId string, limit int) ([]*entity.ConversationMessage, error) {
	if limit <= 0 {
		return []*entity.ConversationMessage{}, nil
	}
	messages := make([]*entity.ConversationMessage, 0)
	err := r.DBWithContext(ctx).Model(&model.ConversationMessage{}).
		Where("conversation_id = ?", conversationId).
		Where("EXISTS (SELECT 1 FROM conversation WHERE conversation.conversation_id = conversation_message.conversation_id AND conversation.user_id = ? AND conversation.deleted = 0)", userId).
		Order("seq DESC").
		Limit(limit).
		Find(&messages).Error
	if err != nil {
		return nil, fmt.Errorf("查询会话 %s 的消息列表: %w", conversationId, err)
	}
	return messages, nil
}
