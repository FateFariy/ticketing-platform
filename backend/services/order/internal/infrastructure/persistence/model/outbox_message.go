package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// OutboxMessage outbox 消息表行模型
type OutboxMessage struct {
	common.Model
	MessageId   string         `gorm:"column:message_id;type:varchar(64)"`
	MessageType enum.MsgType   `gorm:"column:message_type;type:tinyint"`
	Payload     common.JSON    `gorm:"column:payload;type:json"`
	Status      enum.MsgStatus `gorm:"column:status;type:tinyint"`
	RetryCount  int8           `gorm:"column:retry_count;type:tinyint"`
	NextRetryAt *time.Time     `gorm:"column:next_retry_at"`
}
