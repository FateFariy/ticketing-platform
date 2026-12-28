package enum

import "strings"

// ProgramSort 检索排序字段；归一后由仓储映射为固定 ORDER BY 片段，协议原始字符串不进入 SQL
type ProgramSort string

const (
	ProgramSortDefault ProgramSort = "default" // 售卖开始时间倒序
	ProgramSortTime    ProgramSort = "time"    // 最早未删除场次时间
	ProgramSortPrice   ProgramSort = "price"   // 最低票价
)

// IsValid 判断是否为支持的检索排序字段
func (s ProgramSort) IsValid() bool {
	switch s {
	case ProgramSortDefault, ProgramSortTime, ProgramSortPrice:
		return true
	default:
		return false
	}
}

// SortDirection 检索排序方向，只对 time / price 生效
type SortDirection string

const (
	SortDirectionAsc  SortDirection = "asc"  // 升序
	SortDirectionDesc SortDirection = "desc" // 降序
)

// IsValid 判断是否为支持的排序方向
func (d SortDirection) IsValid() bool {
	switch d {
	case SortDirectionAsc, SortDirectionDesc:
		return true
	default:
		return false
	}
}

// NormalizeProgramSort 把未传与非识别取值回落为默认排序
func NormalizeProgramSort(raw string) ProgramSort {
	sort := ProgramSort(strings.TrimSpace(raw))
	if sort.IsValid() {
		return sort
	}
	return ProgramSortDefault
}

// NormalizeSortDirection 把未传与非识别取值回落为升序
func NormalizeSortDirection(raw string) SortDirection {
	dir := SortDirection(strings.TrimSpace(raw))
	if dir.IsValid() {
		return dir
	}
	return SortDirectionAsc
}
