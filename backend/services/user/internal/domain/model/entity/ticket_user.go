package entity

type IdType = int32

// 证件类型取值
const (
	IdTypeIDCard              IdType = iota + 1 // 身份证
	IdTypeHKMacaoResidence                      // 港澳台居民居住证
	IdTypeHKMacaoMainlandPass                   // 港澳居民来往内地通行证
	IdTypeTaiwanPass                            // 台湾居民来往内地通行证
	IdTypePassport                              // 护照
	IdTypeForeignerPermanent                    // 外国人永久居住证
)

// TicketUser 购票人领域实体，归属某个用户名下的实名购票人信息
type TicketUser struct {
	ID       int64  `gorm:"column:id"`        // 主键（雪花）
	UserId   int64  `gorm:"column:user_id"`   // 所属用户 ID
	RelName  string `gorm:"column:rel_name"`  // 真实姓名
	IdType   IdType `gorm:"column:id_type"`   // 证件类型，取值见 IdType 系列常量
	IdNumber string `gorm:"column:id_number"` // 证件号码
}
