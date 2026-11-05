// decimal.go 定义全仓共享的浮点表示与构造、解析入口。
// 业务代码只依赖本包，不直接 import github.com/shopspring/decimal。
// decimal.Decimal 已实现 sql.Scanner 与 driver.Valuer，可直接作为 GORM 字段映射 DECIMAL 列

package common

import "github.com/shopspring/decimal"

// Decimal 全仓统一浮点类型别名，对应 shopspring/decimal，避免原生 float64 二进制误差
type Decimal = decimal.Decimal

// NewFromString 把十进制字符串解析为 Decimal，格式非法时返回错误
func NewFromString(value string) (Decimal, error) {
	return decimal.NewFromString(value)
}

// NewFromInt 把 int64 整数转换为 Decimal，用于数量等定点乘数
func NewFromInt(value int64) Decimal {
	return decimal.NewFromInt(value)
}

// RequireFromString 解析必然合法的十进制字符串，格式非法时 panic
func RequireFromString(value string) Decimal {
	return decimal.RequireFromString(value)
}
