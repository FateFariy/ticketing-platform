package model

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// ConversationTurn conversation_turn 表行模型
type ConversationTurn struct {
	common.AuditModel
	TurnId         string                   `gorm:"column:turn_id;type:varchar(64);primaryKey"`       // 轮次 ID（业务主键）
	ConversationId string                   `gorm:"column:conversation_id;type:varchar(64)"`          // 所属会话 ID
	UserId         int64                    `gorm:"column:user_id"`                                   // 所属用户 ID
	Question       string                   `gorm:"column:question;type:mediumtext"`                  // 用户提问
	Answer         string                   `gorm:"column:answer;type:mediumtext"`                    // 助手回答
	ProgramCards   []*vo.ProgramCard        `gorm:"column:program_cards;type:json;serializer:json"`   // 当轮节目卡快照
	CardMarkers    []*vo.CardMarker         `gorm:"column:card_markers;type:json;serializer:json"`    // 卡片段插入位置
	ExecutionTrace []*vo.ExecutionTraceItem `gorm:"column:execution_trace;type:json;serializer:json"` // 当轮执行轨迹
}
