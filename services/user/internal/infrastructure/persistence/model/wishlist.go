package model

import "time"

// Wishlist wishlist 表行模型：复合主键关系表
type Wishlist struct {
	UserId    int64     `gorm:"column:user_id;type:bigint;primaryKey"`          // 用户 ID（雪花）
	ProgramId int64     `gorm:"column:program_id;type:bigint;primaryKey"`       // 节目 ID（雪花）
	CreatedAt time.Time `gorm:"column:created_at;type:datetime;autoCreateTime"` // 创建时间
	UpdatedAt time.Time `gorm:"column:updated_at;type:datetime;autoUpdateTime"` // 更新时间
}
