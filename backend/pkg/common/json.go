package common

import "gorm.io/datatypes"

// JSON 全仓统一 GORM JSON 列别名, 底层为 datatypes.JSON ([]byte), 已内置 Scanner/Valuer
type JSON = datatypes.JSON
