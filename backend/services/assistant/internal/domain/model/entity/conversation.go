package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// Conversation 会话，持有会话执行权与租约字段
type Conversation struct {
	ConversationId string     `gorm:"column:conversation_id"` // 会话 ID
	UserId         int64      `gorm:"column:user_id"`         // 所属用户 ID
	Title          string     `gorm:"column:title"`           // 会话标题，取首条用户提问
	ClaimedBy      *string    `gorm:"column:claimed_by"`      // 当前执行权持有者，空表示未被占用
	ClaimedAt      *time.Time `gorm:"column:claimed_at"`      // 执行权获取时间
	ClaimExpireAt  *time.Time `gorm:"column:claim_expire_at"` // 执行权租约到期时间
	UpdatedAt      time.Time  `gorm:"column:updated_at"`      // 更新时间
}

// Acquire 抢占会话执行权：租约仍有效时返回 6001，否则写入持有者、抢占时间与到期时间
func (s *Conversation) Acquire(owner string, now time.Time, ttl time.Duration) error {
	if s.ClaimedBy != nil && s.ClaimExpireAt != nil && s.ClaimExpireAt.After(now) {
		return errorx.ErrConversationBusy
	}
	s.ClaimedBy = utils.Pointer(owner)
	s.ClaimedAt = utils.Pointer(now)
	s.ClaimExpireAt = utils.Pointer(now.Add(ttl))
	return nil
}
