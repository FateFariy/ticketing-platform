package entity

// Favorite 用户节目收藏关系实体，只承载用户与节目标识
type Favorite struct {
	UserId    int64 `gorm:"column:user_id"`    // 用户 ID（雪花）
	ProgramId int64 `gorm:"column:program_id"` // 节目 ID（雪花）
}
