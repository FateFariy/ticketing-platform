package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// AgentRun 轮次，新建即处于 running 状态
type AgentRun struct {
	RunId          string         `gorm:"column:run_id"`          // 轮次 ID
	ConversationId string         `gorm:"column:conversation_id"` // 所属会话 ID
	UserId         int64          `gorm:"column:user_id"`         // 所属用户 ID
	Status         enum.RunStatus `gorm:"column:status"`          // 轮次状态
	FinalText      *string        `gorm:"column:final_text"`      // 最终回答文本，未结束为空
	Steps          int32          `gorm:"column:steps"`           // 已执行步数
	FinishedAt     *time.Time     `gorm:"column:finished_at"`     // 结束时间，未结束为空
}

// NewAgentRun 构造轮次实体，初始状态固定为运行中
func NewAgentRun(runId, conversationId string, userId int64) *AgentRun {
	return &AgentRun{
		RunId:          runId,
		ConversationId: conversationId,
		UserId:         userId,
		Status:         enum.RunStatusRunning,
	}
}

// TransitTo 轮次状态流转：终态不可回退，只允许 running → finished/error/cancelled
func (r *AgentRun) TransitTo(next enum.RunStatus, now time.Time) error {
	if r.Status.IsTerminal() {
		return errorx.ErrRunTerminal
	}
	if !canTransit(r.Status, next) {
		return errorx.ErrRunTransition.Format(r.Status, next)
	}
	r.Status = next
	if next.IsTerminal() {
		r.FinishedAt = utils.Pointer(now)
	}
	return nil
}

// canTransit 判断状态流转是否为允许的边：仅 running → finished/error/cancelled
func canTransit(from, to enum.RunStatus) bool {
	if from != enum.RunStatusRunning {
		return false
	}
	switch to {
	case enum.RunStatusFinished, enum.RunStatusError, enum.RunStatusCancelled:
		return true
	default:
		return false
	}
}
