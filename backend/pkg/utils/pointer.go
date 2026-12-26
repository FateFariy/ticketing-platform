package utils

func PointerOrDefault[T any](value *T, defaultValue T) T {
	if value == nil {
		return defaultValue
	}
	return *value
}

func Pointer[T any](value T) *T {
	return &value
}

// ClonePointer 复制指针指向的值并返回新指针，nil 原样返回。
// 仅适用于值语义类型，T 内部的引用字段仍与源共享，不用于深拷贝。
func ClonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	return Pointer(*value)
}

// ClonePointers 复制指针切片，逐元素复制指向的值，nil 入参仍返回 nil。
// 仅适用于值语义类型，元素内部的引用字段仍与源共享。
func ClonePointers[T any](values []*T) []*T {
	if values == nil {
		return nil
	}
	return Map(values, ClonePointer[T])
}

func PointerOrZero[T any](value *T) *T {
	if value == nil {
		var zero T
		return &zero
	}
	return value
}
