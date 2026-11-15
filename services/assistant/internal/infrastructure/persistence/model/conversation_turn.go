package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// ConversationTurn conversation_turn 表行模型
type ConversationTurn struct {
	common.AuditModel
	TurnId         string `gorm:"column:turn_id;type:varchar(64);primaryKey"` // 轮次 ID（业务主键）
	ConversationId string `gorm:"column:conversation_id;type:varchar(64)"`    // 所属会话 ID
	UserId         int64  `gorm:"column:user_id"`                             // 所属用户 ID
	Question       string `gorm:"column:question;type:mediumtext"`            // 用户提问
	Answer         string `gorm:"column:answer;type:mediumtext"`              // 助手回答
}
