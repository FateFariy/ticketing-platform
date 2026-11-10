package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// AgentRun 轮次，新建即处于 running 状态
type AgentRun struct {
	RunId          string         `gorm:"column:run_id"`          // 轮次 ID
	ConversationId string         `gorm:"column:conversation_id"` // 所属会话 ID
	UserId         string         `gorm:"column:user_id"`         // 所属用户 ID
	Status         enum.RunStatus `gorm:"column:status"`          // 轮次状态
	FinalText      *string        `gorm:"column:final_text"`      // 最终回答文本，未结束为空
	Steps          int32          `gorm:"column:steps"`           // 已执行步数
	FinishedAt     *time.Time     `gorm:"column:finished_at"`     // 结束时间，未结束为空
}

// NewAgentRun 构造轮次实体，初始状态固定为运行中
func NewAgentRun(runId, conversationId, userId string) *AgentRun {
	return &AgentRun{
		RunId:          runId,
		ConversationId: conversationId,
		UserId:         userId,
		Status:         enum.RunStatusRunning,
	}
}
