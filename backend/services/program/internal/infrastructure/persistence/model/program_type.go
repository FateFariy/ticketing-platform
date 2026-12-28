// Package model 定义 program 服务的 GORM 行模型
package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// ProgramType program_type 表行模型，父子层级经 parent_id 自引用表达
type ProgramType struct {
	common.Model
	ParentId int64  `gorm:"column:parent_id;type:bigint"` // 父类型 ID，0 表示根
	Name     string `gorm:"column:name;type:varchar(64)"` // 类型名称
	Sort     int32  `gorm:"column:sort;type:int"`         // 同层排序，升序
	Listed   int32  `gorm:"column:listed;type:tinyint"`   // 0 停用 1 启用
}
