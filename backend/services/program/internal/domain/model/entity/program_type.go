// Package entity 定义 program 领域实体
package entity

// ProgramType 节目类型实体，Children 只在领域层组树时填充，不参与数据库扫描
type ProgramType struct {
	ID       int64          `gorm:"column:id"`        // 类型 ID
	ParentId int64          `gorm:"column:parent_id"` // 父类型 ID，0 表示根
	Name     string         `gorm:"column:name"`      // 类型名称
	Sort     int32          `gorm:"column:sort"`      // 同层排序，升序
	Listed   int32          `gorm:"column:listed"`    // 0 停用 1 启用
	Children []*ProgramType `gorm:"-"`                // 子类型，仅内存组树使用
}
