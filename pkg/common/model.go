package common

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
)

type Model struct {
	ID int64 `gorm:"column:id;primaryKey"`
	AuditModel
}

type AuditModel struct {
	CreatedAt time.Time             `gorm:"column:created_at;type:datetime;autoCreateTime"`
	UpdatedAt time.Time             `gorm:"column:updated_at;type:datetime;autoUpdateTime"`
	Deleted   soft_delete.DeletedAt `gorm:"column:deleted;softDelete:flag"`
}

func (m *Model) BeforeCreate(tx *gorm.DB) error {
	if m.ID == 0 {
		m.ID = utils.GetSnowflakeNextID()
	}
	return nil
}
