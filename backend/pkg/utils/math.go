package utils

func Abs[T ~int | ~int64 | ~float64 | ~float32](v T) T {
	if v < 0 {
		return -v
	}
	return v
}
