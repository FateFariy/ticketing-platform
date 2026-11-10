package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// AgentRun agent_run 表行模型
type AgentRun struct {
	common.AuditModel
	RunId          string     `gorm:"column:run_id;type:varchar(64);primaryKey"` // 运行 ID
	ConversationId string     `gorm:"column:conversation_id;type:varchar(64)"`   // 所属会话 ID
	UserId         string     `gorm:"column:user_id;type:varchar(64)"`           // 发起运行的用户 ID
	Status         string     `gorm:"column:status;type:varchar(16)"`            // 运行状态
	FinalText      *string    `gorm:"column:final_text;type:mediumtext"`         // 运行结束时的最终文本
	Steps          int32      `gorm:"column:steps;type:int"`                     // 运行消耗的步数
	FinishedAt     *time.Time `gorm:"column:finished_at;type:datetime"`          // 运行结束时间
}
