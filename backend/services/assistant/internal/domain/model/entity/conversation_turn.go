// Package entity 定义 assistant 域的持久化实体
package entity

import "time"

// ConversationTurn 会话中的一轮问答，按创建时间排序
type ConversationTurn struct {
	TurnId         string    `gorm:"column:turn_id"`         // 轮次 ID
	ConversationId string    `gorm:"column:conversation_id"` // 所属会话 ID
	UserId         int64     `gorm:"column:user_id"`         // 所属用户 ID
	Question       string    `gorm:"column:question"`        // 用户提问
	Answer         string    `gorm:"column:answer"`          // 助手回答，未成功收口时为空
	CreatedAt      time.Time `gorm:"column:created_at"`      // 创建时间
}
