package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
)

// AssistantLogic assistant 领域逻辑入口
type AssistantLogic interface {
	// Run 执行一轮对话生成，事件经传入的发射口推流；userId 由接入层显式传入
	Run(ctx context.Context, emit adapter.Emitter, userId, conversationId, message string) error

	// GetRun 按归属查询轮次运行态
	GetRun(ctx context.Context, userId, runId string) (*entity.AgentRun, error)

	// CancelRun 取消运行中的轮次，幂等返回终态
	CancelRun(ctx context.Context, userId, runId string) (*entity.AgentRun, error)

	// ListMessages 按会话列出最近轮次问答对，按创建时间升序返回
	ListMessages(ctx context.Context, userId, conversationId string, limit int) ([]*entity.ConversationTurn, error)
}
