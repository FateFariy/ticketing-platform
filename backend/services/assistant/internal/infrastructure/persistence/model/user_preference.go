package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// UserPreference user_preference 表行模型
type UserPreference struct {
	common.AuditModel
	PreferenceId string `gorm:"column:preference_id;type:varchar(64);primaryKey"` // 偏好 ID（业务主键）
	UserId       int64  `gorm:"column:user_id;type:bigint"`                       // 偏好归属用户 ID
	Schema       string `gorm:"column:schema;type:varchar(32)"`                   // 记忆槽位族：genre / venue / artist
	Slot         string `gorm:"column:slot;type:varchar(32)"`                     // 槽位键
	Value        string `gorm:"column:value;type:varchar(255)"`                   // 槽位取值，覆盖节目目录归一候选上限
	Polarity     string `gorm:"column:polarity;type:varchar(16)"`                 // 极性：正向 / 负向
	Content      string `gorm:"column:content;type:text"`                         // 归一前的用户原话，空表示未记录
}
