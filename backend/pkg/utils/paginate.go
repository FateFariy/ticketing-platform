package utils

import "gorm.io/gorm"

// Paginate 生成 GORM 分页 scope：页码非正取 1，条数默认 20、上限 50
func Paginate[T ~int | ~int64 | ~int32](page T, pageSize T) func(db *gorm.DB) *gorm.DB {
	if page <= 0 {
		page = 1
	}
	switch {
	case pageSize > 50:
		pageSize = 50
	case pageSize <= 0:
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	return func(db *gorm.DB) *gorm.DB {
		return db.Offset(int(offset)).Limit(int(pageSize))
	}
}
