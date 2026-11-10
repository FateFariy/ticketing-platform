// Package entity 定义 assistant 域的持久化实体
package entity

import "time"

// ConversationMessage 会话中的一条轮次消息，按会话内 Seq 递增排序
type ConversationMessage struct {
	MessageId      string    `gorm:"column:message_id"`      // 轮次消息 ID
	ConversationId string    `gorm:"column:conversation_id"` // 所属会话 ID
	Role           string    `gorm:"column:role"`            // 消息角色：user / assistant
	Content        string    `gorm:"column:content"`         // 消息正文
	Seq            int64     `gorm:"column:seq"`             // 会话内顺序号，从 1 开始递增
	CreatedAt      time.Time `gorm:"column:created_at"`      // 创建时间，轮次列表接口需返回
}
