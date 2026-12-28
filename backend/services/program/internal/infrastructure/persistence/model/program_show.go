package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// ProgramShow program_show 表行模型
type ProgramShow struct {
	common.Model
	ProgramId int64     `gorm:"column:program_id;type:bigint"`  // 节目 ID
	ShowTime  time.Time `gorm:"column:show_time;type:datetime"` // 演出时间
}
