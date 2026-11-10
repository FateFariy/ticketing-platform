// Package model 定义 assistant 域四张表的 GORM 行模型
package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Conversation conversation 表行模型
type Conversation struct {
	common.AuditModel
	ConversationId string     `gorm:"column:conversation_id;type:varchar(64);primaryKey"` // 会话 ID（业务主键）
	UserId         string     `gorm:"column:user_id;type:varchar(64)"`                    // 会话所属用户 ID
	ClaimedBy      *string    `gorm:"column:claimed_by;type:varchar(64)"`                 // 当前抢占该会话的实例标识
	ClaimedAt      *time.Time `gorm:"column:claimed_at;type:datetime"`                    // 抢占时间
	ClaimExpireAt  *time.Time `gorm:"column:claim_expire_at;type:datetime"`               // 抢占过期时间
}
