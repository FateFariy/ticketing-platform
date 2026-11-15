package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// UserPreference 用户偏好，唯一键为用户 + 槽位 + 取值
type UserPreference struct {
	PreferenceId string                  `gorm:"column:preference_id"` // 偏好 ID
	UserId       int64                   `gorm:"column:user_id"`       // 所属用户 ID
	Schema       string                  `gorm:"column:schema"`        // 记忆槽位族：genre / venue / artist
	Slot         enum.Slot               `gorm:"column:slot"`          // 槽位
	Value        string                  `gorm:"column:value"`         // 归一化后的取值
	Polarity     enum.PreferencePolarity `gorm:"column:polarity"`      // 偏好极性：prefer / avoid
	Content      string                  `gorm:"column:content"`       // 原始表述
	SourceValue  *string                 `gorm:"column:source_value"`  // 用户原话，空表示未记录
	UpdatedAt    time.Time               `gorm:"column:updated_at"`    // 更新时间
}
