package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// ConversationMessage conversation_message 表行模型
type ConversationMessage struct {
	common.AuditModel
	MessageId      string `gorm:"column:message_id;type:varchar(64);primaryKey"` // 轮次 ID（业务主键）
	ConversationId string `gorm:"column:conversation_id;type:varchar(64)"`       // 所属会话 ID
	Role           string `gorm:"column:role;type:varchar(16)"`                  // 消息角色：user / assistant
	Content        string `gorm:"column:content;type:mediumtext"`                // 消息文本内容
	Seq            int64  `gorm:"column:seq;type:bigint"`                        // 会话内的消息序号
}
