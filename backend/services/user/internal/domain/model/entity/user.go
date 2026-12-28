// Package entity 定义 user 领域实体
package entity

// User 用户领域实体，承载账号主体信息；Password 字段存放 bcrypt 散列，禁止出现明文
type User struct {
	UserId    int64  `gorm:"column:user_id"`    // 用户 ID（雪花）
	Name      string `gorm:"column:name"`       // 用户昵称
	RelName   string `gorm:"column:rel_name"`   // 真实姓名
	Mobile    string `gorm:"column:mobile"`     // 手机号
	Gender    int32  `gorm:"column:gender"`     // 1 男 2 女
	Password  string `gorm:"column:password"`   // bcrypt 散列
	IdNumber  string `gorm:"column:id_number"`  // 身份证号码
	Address   string `gorm:"column:address"`    // 收货地址
	AvatarUrl string `gorm:"column:avatar_url"` // 头像地址
}
