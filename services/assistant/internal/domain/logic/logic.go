package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
)

// AssistantLogic assistant 领域逻辑入口
type AssistantLogic interface {
	// Run 执行一轮对话生成，事件经传入的发射口推流
	Run(ctx context.Context, emit adapter.Emitter, userId int64, conversationId, message string) error

	// GetRun 按归属查询轮次运行态
	GetRun(ctx context.Context, userId int64, runId string) (*entity.AgentRun, error)

	// CancelRun 取消运行中的轮次，幂等返回终态
	CancelRun(ctx context.Context, userId int64, runId string) (*entity.AgentRun, error)

	// ListMessages 按会话列出最近轮次问答对，按创建时间升序返回
	ListMessages(ctx context.Context, userId int64, conversationId string, limit int) ([]*entity.ConversationTurn, error)

	// ListPreferences 按更新时间倒序读取用户偏好
	ListPreferences(ctx context.Context, userId int64, limit int) ([]*entity.UserPreference, error)

	// DeleteUserPreferenceById 按偏好 ID 与用户归属物理删除单条，0 行视为幂等成功
	DeleteUserPreferenceById(ctx context.Context, userId int64, preferenceId string) (int64, error)
}
