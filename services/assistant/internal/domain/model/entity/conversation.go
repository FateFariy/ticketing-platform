package entity

import "time"

// Conversation 会话，持有会话执行权与租约字段
type Conversation struct {
	ConversationId string     `gorm:"column:conversation_id"` // 会话 ID
	UserId         string     `gorm:"column:user_id"`         // 所属用户 ID
	ClaimedBy      *string    `gorm:"column:claimed_by"`      // 当前执行权持有者，空表示未被占用
	ClaimedAt      *time.Time `gorm:"column:claimed_at"`      // 执行权获取时间
	ClaimExpireAt  *time.Time `gorm:"column:claim_expire_at"` // 执行权租约到期时间
}

// NewConversation 构造会话，执行权字段保持未占用
func NewConversation(conversationId, userId string) *Conversation {
	return &Conversation{ConversationId: conversationId, UserId: userId}
}
