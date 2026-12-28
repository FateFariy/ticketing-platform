package entity

import "time"

// ShowTime 场次实体
type ShowTime struct {
	ID        int64     `gorm:"column:id"`         // 场次 ID
	ProgramId int64     `gorm:"column:program_id"` // 节目 ID
	ShowTime  time.Time `gorm:"column:show_time"`  // 演出时间
}
