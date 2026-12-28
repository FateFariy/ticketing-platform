package persistence

import (
	"context"
	"fmt"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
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
		UserId:         turn.UserId,
		Question:       turn.Question,
		Answer:         turn.Answer,
		ProgramCards:   utils.NonNil(turn.ProgramCards),
		CardMarkers:    utils.NonNil(turn.CardMarkers),
		ExecutionTrace: utils.NonNil(turn.ExecutionTrace),
	}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("写入会话 %s 轮次 %s: %w", turn.ConversationId, turn.TurnId, err)
	}
	return nil
}

// UpdateTurnContent 以轮次实体按轮次 ID 与会话 ID 一次补写助手回答、节目卡快照、插入位置与执行轨迹
func (r *ConversationTurnRepositoryImpl) UpdateTurnContent(ctx context.Context, turn *entity.ConversationTurn) error {
	err := r.DBWithContext(ctx).Model(&model.ConversationTurn{}).
		Where("turn_id = ? AND conversation_id = ?", turn.TurnId, turn.ConversationId).
		Select("answer", "program_cards", "card_markers", "execution_trace").
		Updates(&model.ConversationTurn{
			Answer:         turn.Answer,
			ProgramCards:   turn.ProgramCards,
			CardMarkers:    turn.CardMarkers,
			ExecutionTrace: utils.NonNil(turn.ExecutionTrace),
		}).Error
	if err != nil {
		return fmt.Errorf("补写会话 %s 轮次 %s 回答: %w", turn.ConversationId, turn.TurnId, err)
	}
	return nil
}

// ListTurnByUser 按用户归属列出 created_at 不早于 since 的最近轮次，按 created_at 倒序返回
func (r *ConversationTurnRepositoryImpl) ListTurnByUser(ctx context.Context, userId int64, limit int, since time.Time) ([]*entity.ConversationTurn, error) {
	turns := make([]*entity.ConversationTurn, 0)
	if limit <= 0 {
		return turns, nil
	}
	err := r.DBWithContext(ctx).Model(&model.ConversationTurn{}).
		Where("user_id = ? AND created_at >= ?", userId, since).
		Order("created_at DESC").
		Limit(limit).
		Find(&turns).Error
	if err != nil {
		return nil, fmt.Errorf("查询用户 %d 的轮次列表: %w", userId, err)
	}
	return turns, nil
}

// DeleteTurnsBefore 软删除用户 created_at 早于 since 的轮次，返回受影响行数
func (r *ConversationTurnRepositoryImpl) DeleteTurnsBefore(ctx context.Context, userId int64, since time.Time) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.ConversationTurn{}).
		Where("user_id = ? AND created_at < ?", userId, since).
		Delete(&model.ConversationTurn{})
	if result.Error != nil {
		return 0, fmt.Errorf("清理用户 %d 窗口外轮次: %w", userId, result.Error)
	}
	return result.RowsAffected, nil
}
