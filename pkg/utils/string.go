package utils

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/strutil"
)

func EqualsIgnoreCase(a, b string) bool {
	return strings.EqualFold(a, b)
}

// ContainsFold 忽略大小写的子串包含判定（str 是否包含 substr；任一参数为空返回 false）
func ContainsFold(str, substr string) bool {
	if str == "" || substr == "" {
		return false
	}
	return strings.Contains(strings.ToLower(str), strings.ToLower(substr))
}

// ContainsEqualFold 判断候选切片是否包含与目标去首尾空白后忽略大小写相等的项；目标为空白时返回 false
func ContainsEqualFold(candidates []string, target string) bool {
	value := strings.TrimSpace(target)
	if value == "" {
		return false
	}
	return slices.ContainsFunc(candidates, func(candidate string) bool {
		return strings.EqualFold(strings.TrimSpace(candidate), value)
	})
}

func BlankToDefault(s string, defaultValue string) string {
	space := strings.TrimSpace(s)
	if space == "" {
		return defaultValue
	}
	return space
}

// ClipHead 截取头部
func ClipHead(text string, maxChars int) string {
	normalized := strutil.Trim(text)
	runes := []rune(normalized)
	if len(runes) <= maxChars {
		return normalized
	}
	return string(runes[:maxChars]) + "…"
}

// Join 连接字符串
func Join[T any](values []T, sep string) string {
	var sb strings.Builder
	for i, id := range values {
		if i > 0 {
			sb.WriteString(sep)
		}
		sb.WriteString(convertor.ToString(id))
	}
	return sb.String()
}

func Len(str string) int {
	return utf8.RuneCountInString(str)
}

func FilterBlank(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, k := range raw {
		space := strings.TrimSpace(k)
		if space != "" {
			out = append(out, space)
		}
	}
	return out
}

func ToString[T any](v T) string {
	return strutil.Trim(convertor.ToString(v))
}

func IsNotBlank(str string) bool {
	return strutil.IsNotBlank(str)
}

func IsBlank(str string) bool {
	return strutil.IsBlank(str)
}

func Trim(str string) string {
	if str == "" {
		return ""
	}
	return strutil.Trim(str)
}

// CompactWhitespace 去除字符串首尾的空白，并将中间连续的空白字符（空格、制表符、换行等）压缩为单个空格
func CompactWhitespace(s string) string {
	s = Trim(s)
	if s == "" {
		return ""
	}
	return strings.Join(strings.Fields(s), " ")
}
