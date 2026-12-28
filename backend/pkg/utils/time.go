package utils

import (
	"fmt"
	"time"
)

var zoneUTC8 = time.FixedZone("UTC+8", 8*60*60) // 固定 UTC+8 时区

// ZoneUTC8 返回全仓统一使用的固定 UTC+8 时区
func ZoneUTC8() *time.Location {
	return zoneUTC8
}

// ParseDateRange 把 YYYY-MM-DD 日期边界按 UTC+8 换算为当天 00:00:00.000 与 23:59:59.999
func ParseDateRange(from, to string) (time.Time, time.Time, error) {
	var start, end time.Time
	if from != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, from, zoneUTC8)
		if err != nil {
			return start, end, fmt.Errorf("解析 dateFrom %q: %w", from, err)
		}
		start = DayStart(parsed)
	}
	if to != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, to, zoneUTC8)
		if err != nil {
			return start, end, fmt.Errorf("解析 dateTo %q: %w", to, err)
		}
		end = DayEnd(parsed)
	}
	return start, end, nil
}

// DayStart 返回当天 00:00:00（UTC+8）
func DayStart(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zoneUTC8)
}

func DayEnd(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 59, 999999999, zoneUTC8)
}

// DateRange 返回当天 00:00:00.000 与 23:59:59.999（UTC+8）
func DateRange(day time.Time) (time.Time, time.Time) {
	return DayStart(day), DayEnd(day)
}

// WeekStart 返回所在周的周一 00:00:00（UTC+8、周一起始）
func WeekStart(day time.Time) time.Time {
	offset := (int(day.Weekday()) + 6) % 7
	return AddDays(DayStart(day), -offset)
}

// AddDays 返回 day 加 days 天后的时刻，时分秒与时区保持不变
func AddDays(day time.Time, days int) time.Time {
	return day.AddDate(0, 0, days)
}

// FormatDateTime 把时间格式化为 UTC+8 的 YYYY-MM-DD HH:mm:ss
func FormatDateTime(t time.Time) string {
	return t.In(zoneUTC8).Format(time.DateTime)
}

// FormatDateOnly 把时间格式化为 UTC+8 的 YYYY-MM-DD
func FormatDateOnly(t time.Time) string {
	return t.In(zoneUTC8).Format(time.DateOnly)
}

// parse 按指定 layout 和 UTC+8 时区解析时间；空串返回零值与错误
func parse(layout, value string) (time.Time, error) {
	value = Trim(value)
	if value == "" {
		return time.Time{}, fmt.Errorf("时间不能为空")
	}
	return time.ParseInLocation(layout, value, zoneUTC8)
}

// ParseDateTime 按 UTC+8 解析 YYYY-MM-DD HH:mm:ss；空串返回零值与错误
func ParseDateTime(value string) (time.Time, error) {
	return parse(time.DateTime, value)
}

// ParseDateOnly 按 UTC+8 解析 YYYY-MM-DD；空串返回零值与错误
func ParseDateOnly(value string) (time.Time, error) {
	return parse(time.DateOnly, value)
}
