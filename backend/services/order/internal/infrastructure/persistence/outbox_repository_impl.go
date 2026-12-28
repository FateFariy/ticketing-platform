package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence/model"
)

// OutboxRepositoryImpl 本地消息 outbox 仓储实现，事务由 TxManager 统一管理
type OutboxRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.OutboxRepository = (*OutboxRepositoryImpl)(nil)

// NewOutboxRepository 构造 outbox 仓储
func NewOutboxRepository(tx *infra.TxManager) *OutboxRepositoryImpl {
	return &OutboxRepositoryImpl{TxManager: tx}
}

// InsertMessage 按 message_id 幂等写入消息，唯一键冲突时保留已有记录
func (r *OutboxRepositoryImpl) InsertMessage(ctx context.Context, message *entity.OutboxMessage) error {
	row := &model.OutboxMessage{
		MessageId:   message.MessageId,
		MessageType: message.MessageType,
		Payload:     message.Payload,
		Status:      message.Status,
		RetryCount:  message.RetryCount,
		NextRetryAt: message.NextRetryAt,
	}
	if err := r.DBWithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "message_id"}},
		DoNothing: true,
	}).Create(row).Error; err != nil {
		return fmt.Errorf("写入本地消息 %s: %w", message.MessageId, err)
	}
	return nil
}

// SelectMessageByMessageId 按 message_id 查询消息，不存在返回 4008
func (r *OutboxRepositoryImpl) SelectMessageByMessageId(ctx context.Context, messageId string) (*entity.OutboxMessage, error) {
	var message entity.OutboxMessage
	if err := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("message_id = ?", messageId).First(&message).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorx.ErrMessageNotFound.Format(messageId)
		}
		return nil, fmt.Errorf("查询本地消息 %s: %w", messageId, err)
	}
	return &message, nil
}

// ListDueMessages 扫描到期可投递消息，按到期时间升序且单次条数有界
func (r *OutboxRepositoryImpl) ListDueMessages(ctx context.Context, now time.Time,
	maxRetry int8, limit int) ([]*entity.OutboxMessage, error) {
	messages := make([]*entity.OutboxMessage, 0, limit)
	if err := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("status IN ?", []enum.MsgStatus{enum.MsgStatusPending, enum.MsgStatusFailed}).
		Where("retry_count < ?", maxRetry).
		Where("next_retry_at IS NULL OR next_retry_at <= ?", now).
		Order("next_retry_at ASC").
		Limit(limit).
		Find(&messages).Error; err != nil {
		return nil, fmt.Errorf("扫描到期本地消息: %w", err)
	}
	return messages, nil
}

// UpdateMessageClaim 条件抢占待投递消息，只有状态仍为待投递或失败时才置为已分发
func (r *OutboxRepositoryImpl) UpdateMessageClaim(ctx context.Context, messageId string) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("message_id = ? AND status IN ?", messageId,
			[]enum.MsgStatus{enum.MsgStatusPending, enum.MsgStatusFailed}).
		Update("status", enum.MsgStatusDispatched)
	if result.Error != nil {
		return 0, fmt.Errorf("抢占本地消息 %s: %w", messageId, result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateMessageConsumed 把消息置为已消费
func (r *OutboxRepositoryImpl) UpdateMessageConsumed(ctx context.Context, messageId string) error {
	if err := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("message_id = ?", messageId).
		Update("status", enum.MsgStatusConsumed).Error; err != nil {
		return fmt.Errorf("标记本地消息 %s 已消费: %w", messageId, err)
	}
	return nil
}

// UpdateMessageFailed 把消息置为失败并写入重试次数与下次重试时间
func (r *OutboxRepositoryImpl) UpdateMessageFailed(ctx context.Context, messageId string,
	retryCount int8, nextRetryAt time.Time) error {
	if err := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("message_id = ?", messageId).
		Updates(map[string]any{
			"status":        enum.MsgStatusFailed,
			"retry_count":   retryCount,
			"next_retry_at": nextRetryAt,
		}).Error; err != nil {
		return fmt.Errorf("标记本地消息 %s 投递失败: %w", messageId, err)
	}
	return nil
}

// UpdateMessageReclaimed 回收超过租约仍停留在已分发状态的消息，覆盖全部消息类型
func (r *OutboxRepositoryImpl) UpdateMessageReclaimed(ctx context.Context, deadline, nextRetryAt time.Time) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("status = ? AND updated_at <= ?", enum.MsgStatusDispatched, deadline).
		Updates(map[string]any{
			"status":        enum.MsgStatusFailed,
			"next_retry_at": nextRetryAt,
		})
	if result.Error != nil {
		return 0, fmt.Errorf("回收滞留本地消息: %w", result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateMessageSuperseded 仅当消息仍为待投递时置为已消费，返回受影响行数
func (r *OutboxRepositoryImpl) UpdateMessageSuperseded(ctx context.Context, messageId string) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("message_id = ? AND status = ?", messageId, enum.MsgStatusPending).
		Update("status", enum.MsgStatusConsumed)
	if result.Error != nil {
		return 0, fmt.Errorf("抢占本地消息 %s: %w", messageId, result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateMessagePayload 仅在消息仍为待投递时更新 payload 与 next_retry_at，返回受影响行数
func (r *OutboxRepositoryImpl) UpdateMessagePayload(ctx context.Context, messageId string,
	payload []byte, nextRetryAt *time.Time) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.OutboxMessage{}).
		Where("message_id = ? AND status = ?", messageId, enum.MsgStatusPending).
		Updates(map[string]any{"payload": payload, "next_retry_at": nextRetryAt})
	if result.Error != nil {
		return 0, fmt.Errorf("更新本地消息 %s payload: %w", messageId, result.Error)
	}
	return result.RowsAffected, nil
}
