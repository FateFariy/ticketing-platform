package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// TicketUser ticket_user 表行模型
type TicketUser struct {
	common.Model
	UserId   int64  `gorm:"column:user_id;type:bigint"`        // 所属用户 ID
	RelName  string `gorm:"column:rel_name;type:varchar(64)"`  // 真实姓名
	IdType   int32  `gorm:"column:id_type;type:tinyint"`       // 1 身份证 2 港澳台居民居住证 3 港澳居民来往内地通行证 4 台湾居民来往内地通行证 5 护照 6 外国人永久居住证
	IdNumber string `gorm:"column:id_number;type:varchar(64)"` // 证件号码
}
