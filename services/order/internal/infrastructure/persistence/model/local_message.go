package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// LocalMessage 本地消息表行模型
type LocalMessage struct {
	common.Model
	MessageId   string      `gorm:"column:message_id;type:varchar(64)"`
	MessageType int8        `gorm:"column:message_type;type:tinyint"`
	Payload     common.JSON `gorm:"column:payload;type:json"`
	Status      int8        `gorm:"column:status;type:tinyint"`
	RetryCount  int8        `gorm:"column:retry_count;type:tinyint"`
	NextRetryAt *time.Time  `gorm:"column:next_retry_at"`
}
