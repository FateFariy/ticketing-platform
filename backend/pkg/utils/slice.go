package utils

import (
	"slices"
	"strings"
)

// MapBy 映射切片
func MapBy[T any, K comparable, V any](slice []T, keyFunc func(T) (K, V)) map[K]V {
	if slice == nil {
		return nil
	}

	if len(slice) == 0 {
		return map[K]V{}
	}

	maps := make(map[K]V, len(slice))
	for _, item := range slice {
		key, value := keyFunc(item)
		maps[key] = value
	}
	return maps
}

// GroupBy 分组
func GroupBy[T any, K comparable, V any](slice []T, valueFunc func(T) (K, V)) map[K][]V {
	result := make(map[K][]V, len(slice))
	for _, item := range slice {
		key, value := valueFunc(item)
		result[key] = append(result[key], value)
	}
	return result
}

// Map 映射切片
func Map[T, V any](slice []T, mapper func(T) V) []V {
	result := make([]V, len(slice))
	for i, item := range slice {
		result[i] = mapper(item)
	}
	return result
}

// Filter 过滤切片
func Filter[T any](slice []T, predicate func(T) bool) []T {
	result := make([]T, 0, len(slice))
	for _, item := range slice {
		if predicate(item) {
			result = append(result, item)
		}
	}
	return result
}

// Limit 截断切片
func Limit[T any, V int | int64 | int32](slice []T, limit V) []T {
	if len(slice) == 0 {
		return []T{}
	}
	if int(limit) >= len(slice) {
		return slice
	}
	return slice[:limit]
}

func Distinct[T comparable](slice []T) []T {
	return distinctBy(slice, func(t T) T { return t }, false)
}

func DistinctFunc[T any, V comparable](slice []T, keyFunc func(T) V) []T {
	return distinctBy(slice, keyFunc, false)
}

// DistinctKeepLast 按 key 去重：保留首次出现的位置，取值取最后一次出现的那条
func DistinctKeepLast[T any, V comparable](items []T, keyFunc func(T) V) []T {
	if len(items) == 0 {
		return nil
	}
	return distinctBy(items, keyFunc, true)
}

// distinctBy 按 key 去重；keepLast 为真时位置取首次、取值取最后一条
func distinctBy[T any, V comparable](items []T, keyFunc func(T) V, keepLast bool) []T {
	result := make([]T, 0, len(items))
	index := make(map[V]int, len(items))
	for _, item := range items {
		key := keyFunc(item)
		at, ok := index[key]
		if !ok {
			index[key] = len(result)
			result = append(result, item)
			continue
		}
		if keepLast {
			result[at] = item
		}
	}
	return result
}

// NormalizeValues 拆分逗号分隔的多值参数、去空白、去重；lower 为真时归一为小写
func NormalizeValues(raw []string, lower bool) []string {
	parts := make([]string, 0, len(raw))
	for _, item := range raw {
		parts = append(parts, strings.Split(item, ",")...)
	}
	parts = FilterBlank(parts)
	if lower {
		parts = Map(parts, strings.ToLower)
	}
	return Distinct(parts)
}

// FilterMapUniqueLimit 过滤并映射切片元素，按 Key 去重后返回前 n 个结果。
// 流程：Filter (bool) -> Map (K, V) -> Unique (K) -> Limit (n)。
// 当 n <= 0 时返回全部去重后的结果。
func FilterMapUniqueLimit[T, V any, K comparable](items []T, n int, keyOf func(T) (K, V, bool)) []V {
	if len(items) == 0 {
		return []V{}
	}
	if n <= 0 {
		n = len(items)
	}
	seen := make(map[K]struct{}, n)
	result := make([]V, 0, n)
	for _, v := range items {
		key, value, keep := keyOf(v)
		if !keep {
			continue
		}
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			result = append(result, value)
		}
		if len(result) >= n {
			break
		}
	}
	return result
}

// FilterUniqueLimit 过滤、去重并截断切片。
// 按 keyOf 返回的键去重，保留前 n 个；n<=0 返回全部。
// keyOf 的 bool 用于过滤，false 则跳过。
func FilterUniqueLimit[T any, K comparable](items []T, n int, keyOf func(T) (K, bool)) []T {
	return FilterMapUniqueLimit(items, n, func(item T) (K, T, bool) {
		key, keep := keyOf(item)
		return key, item, keep
	})
}

// AppendUnique 向切片追加不重复的元素，元素本身需可比较
func AppendUnique[T comparable](target []T, values ...T) []T {
	seen := make(map[T]struct{}, len(target))
	for _, item := range target {
		seen[item] = struct{}{}
	}
	for _, value := range values {
		if _, ok := seen[value]; !ok {
			seen[value] = struct{}{}
			target = append(target, value)
		}
	}
	return target
}

// DistinctTail 保序去重并仅保留最近 max 个元素；max 非正表示不截断
func DistinctTail[T comparable](values []T, max int) []T {
	unique := Distinct(values)
	if max > 0 && len(unique) > max {
		unique = unique[len(unique)-max:]
	}
	return unique
}

// CloneNonNil 复制切片并保证返回非 nil 空切片，避免 JSON 输出 null
func CloneNonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return slices.Clone(values)
}

func NonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

func FindFunc[T any](values []*T, f func(c *T) bool) *T {
	for _, value := range values {
		if f(value) {
			return value
		}
	}
	return nil
}
