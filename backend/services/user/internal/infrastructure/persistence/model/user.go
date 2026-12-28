package model

import "github.com/swiftbit/ticketing-platform/pkg/common"

// User user 表行模型
type User struct {
	common.AuditModel
	UserId    int64  `gorm:"column:user_id;type:bigint;primaryKey"` // 用户 ID（雪花）
	Name      string `gorm:"column:name;type:varchar(64)"`          // 用户昵称
	RelName   string `gorm:"column:rel_name;type:varchar(64)"`      // 真实姓名
	Mobile    string `gorm:"column:mobile;type:varchar(20)"`        // 手机号
	Gender    int32  `gorm:"column:gender;type:tinyint"`            // 1 男 2 女
	Password  string `gorm:"column:password;type:varchar(60)"`      // bcrypt 散列
	IdNumber  string `gorm:"column:id_number;type:varchar(64)"`     // 身份证号码
	Address   string `gorm:"column:address;type:varchar(255)"`      // 收货地址
	AvatarUrl string `gorm:"column:avatar_url;type:varchar(255)"`   // 头像地址
}
