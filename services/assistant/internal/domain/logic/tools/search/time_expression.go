package search

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
)

// errUnparseableTime 时间表述无法解析的内部哨兵；SpecAssembler.Build 据此丢弃时间约束并降级检索
var errUnparseableTime = errors.New("时间表述无法解析")

// specZone 时间解析与比较统一使用的固定东八区
var specZone = utils.ZoneUTC8()

// specClockPattern 匹配「6点」「18点30分以后」等时分说明，时与分均为可选
var specClockPattern = regexp.MustCompile(`^(\d{1,2})([点时:：])(半|\d{1,2}分?)?(以后|之后|后|起|开始)?$`)

// timeExpression 单个时间表述的解析结果：覆盖区间的起止时刻与是否为跨天区间
type timeExpression struct {
	start time.Time // 表述覆盖的起始时刻
	end   time.Time // 表述覆盖的结束时刻
	span  bool      // 表述本身表示一段区间（本周/下周/本周末等），可补齐另一侧
}

// parseTimeWindow 解析时间窗，支持绝对日期、绝对时刻与相对表述；空串表示该侧不限
func parseTimeWindow(from, to string, now time.Time) (fromTime, toTime *time.Time, err error) {
	fromText, toText := utils.Trim(from), utils.Trim(to)
	var fromExpr, toExpr *timeExpression
	if fromText != "" {
		fromExpr, err = resolveTimeExpression(fromText, now)
		if err != nil {
			return nil, nil, err
		}
	}
	if toText != "" {
		toExpr, err = resolveTimeExpression(toText, now)
		if err != nil {
			return nil, nil, err
		}
	}
	if fromExpr != nil {
		fromTime = utils.Pointer(fromExpr.start)
	}
	if toExpr != nil {
		toTime = utils.Pointer(toExpr.end)
	}
	// 区间型表述（本周/下周/本周末）在另一侧缺失时补齐，避免只取到区间端点
	if fromExpr != nil && fromExpr.span && toExpr == nil {
		toTime = utils.Pointer(fromExpr.end)
	}
	if toExpr != nil && toExpr.span && fromExpr == nil {
		fromTime = utils.Pointer(toExpr.start)
	}
	return fromTime, toTime, nil
}

// resolveTimeExpression 解析单个时间表述：绝对格式优先，其次相对表述
func resolveTimeExpression(value string, now time.Time) (*timeExpression, error) {
	text := utils.Trim(value)
	if moment, err := utils.ParseDateTime(text); err == nil {
		return &timeExpression{start: moment, end: moment}, nil
	}
	if day, err := utils.ParseDateOnly(text); err == nil {
		start, end := utils.DateRange(day)
		return &timeExpression{start: start, end: end}, nil
	}
	local := now.In(specZone)
	base, rest, ok := specSplitDayExpression(text, local)
	if !ok {
		start, end := utils.DateRange(local)
		base, rest = &timeExpression{start: start, end: end}, text
	}
	return specApplyTimeOfDay(base, rest)
}

// specSplitDayExpression 解析表述开头的日期词，返回当日/当周区间与剩余时分说明
func specSplitDayExpression(text string, now time.Time) (*timeExpression, string, bool) {
	monday := utils.WeekStart(now)
	addDays := func(n int) time.Time { return utils.AddDays(monday, n) }
	// 周末类优先于整周类，避免「本周末」被「本周」截断
	for _, prefix := range []string{"本周末", "这周末", "这个周末"} {
		if strings.HasPrefix(text, prefix) {
			return specSpanExpression(addDays(5), addDays(6)), text[len(prefix):], true
		}
	}
	if strings.HasPrefix(text, "下周末") {
		return specSpanExpression(addDays(12), addDays(13)), text[len("下周末"):], true
	}
	// 下周X 先于下周整周匹配
	for _, prefix := range []string{"下周", "下星期", "下礼拜"} {
		if !strings.HasPrefix(text, prefix) {
			continue
		}
		rest := text[len(prefix):]
		if weekday, size, ok := specWeekday(rest); ok {
			return specDayExpression(addDays(7 + weekday)), rest[size:], true
		}
		return specSpanExpression(addDays(7), addDays(13)), rest, true
	}
	// 本周X 先于本周整周匹配
	for _, prefix := range []string{"本周", "这周", "本星期", "这星期", "本礼拜", "这礼拜"} {
		if !strings.HasPrefix(text, prefix) {
			continue
		}
		rest := text[len(prefix):]
		if weekday, size, ok := specWeekday(rest); ok {
			return specDayExpression(addDays(weekday)), rest[size:], true
		}
		return specSpanExpression(monday, addDays(6)), rest, true
	}
	// 周X/星期X/礼拜X：按下周一起始落到本周对应日
	for _, prefix := range []string{"星期", "礼拜", "周"} {
		if !strings.HasPrefix(text, prefix) {
			continue
		}
		rest := text[len(prefix):]
		if weekday, size, ok := specWeekday(rest); ok {
			return specDayExpression(addDays(weekday)), rest[size:], true
		}
	}
	offsets := []struct {
		prefix string
		offset int
	}{
		{prefix: "今天", offset: 0},
		{prefix: "今日", offset: 0},
		{prefix: "明天", offset: 1},
		{prefix: "明日", offset: 1},
		{prefix: "后天", offset: 2},
	}
	for _, item := range offsets {
		if strings.HasPrefix(text, item.prefix) {
			return specDayExpression(utils.AddDays(utils.DayStart(now), item.offset)), text[len(item.prefix):], true
		}
	}
	return nil, text, false
}

// specApplyTimeOfDay 把「上午/下午/晚上」「6点以后」等时分说明套用到已有日期区间
func specApplyTimeOfDay(base *timeExpression, rest string) (*timeExpression, error) {
	text := strings.TrimPrefix(utils.CompactWhitespace(rest), "的")
	if text == "" {
		return base, nil
	}
	modifier, remainder := specSplitModifier(text)
	if remainder == "" {
		start, end, ok := specModifierSpan(base.start, base.end, modifier)
		if !ok {
			return nil, errUnparseableTime
		}
		return &timeExpression{start: start, end: end, span: true}, nil
	}
	moment, err := specParseClock(remainder, modifier, base.start)
	if err != nil {
		return nil, err
	}
	// 「6点」与「6点以后」都把下界设到该时刻，不自动补齐上界
	return &timeExpression{start: moment, end: moment}, nil
}

// specSplitModifier 剥离时段修饰词，返回修饰词与剩余文本
func specSplitModifier(text string) (string, string) {
	for _, modifier := range []string{"上午", "早上", "凌晨", "中午", "下午", "晚上", "傍晚"} {
		if strings.HasPrefix(text, modifier) {
			return modifier, text[len(modifier):]
		}
	}
	return "", text
}

// specParseClock 解析时分说明并按修饰词换算为 24 小时制的 UTC+8 时刻
func specParseClock(text, modifier string, day time.Time) (time.Time, error) {
	matches := specClockPattern.FindStringSubmatch(text)
	if matches == nil {
		return time.Time{}, errUnparseableTime
	}
	hour, err := strconv.Atoi(matches[1])
	if err != nil || hour > 24 {
		return time.Time{}, errUnparseableTime
	}
	minute := 0
	switch matches[3] {
	case "":
	case "半":
		minute = 30
	default:
		digits := strings.TrimSuffix(matches[3], "分")
		minute, err = strconv.Atoi(digits)
		if err != nil || minute > 59 {
			return time.Time{}, errUnparseableTime
		}
	}
	hour = specShiftHour(hour, modifier)
	if hour > 23 {
		return time.Time{}, errUnparseableTime
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, specZone), nil
}

// specShiftHour 按上午/下午/晚上等修饰词把 12 小时制换算为 24 小时制
func specShiftHour(hour int, modifier string) int {
	switch modifier {
	case "下午", "晚上", "傍晚":
		if hour < 12 {
			return hour + 12
		}
		return hour
	case "中午":
		if hour < 12 {
			return hour + 12
		}
		return hour
	case "上午", "早上", "凌晨":
		if hour == 12 {
			return 0
		}
		return hour
	default:
		return hour
	}
}

// specModifierSpan 仅有「上午/下午/晚上」时按常规时段收窄当天区间
func specModifierSpan(start, end time.Time, modifier string) (time.Time, time.Time, bool) {
	var startHour, endHour, endMinute int
	switch modifier {
	case "凌晨":
		startHour, endHour, endMinute = 0, 5, 59
	case "早上":
		startHour, endHour, endMinute = 6, 7, 59
	case "上午":
		startHour, endHour, endMinute = 8, 11, 59
	case "中午":
		startHour, endHour, endMinute = 12, 13, 59
	case "下午":
		startHour, endHour, endMinute = 14, 17, 59
	case "晚上", "傍晚":
		startHour, endHour, endMinute = 18, 23, 59
	default:
		return time.Time{}, time.Time{}, false
	}
	from := time.Date(start.Year(), start.Month(), start.Day(), startHour, 0, 0, 0, specZone)
	to := time.Date(end.Year(), end.Month(), end.Day(), endHour, endMinute, 59, 0, specZone)
	return from, to, true
}

// specWeekday 识别「一~日/天」对应的周一起始序号与字节长度
func specWeekday(text string) (int, int, bool) {
	if text == "" {
		return 0, 0, false
	}
	first, size := utf8.DecodeRuneInString(text)
	switch first {
	case '一':
		return 0, size, true
	case '二':
		return 1, size, true
	case '三':
		return 2, size, true
	case '四':
		return 3, size, true
	case '五':
		return 4, size, true
	case '六':
		return 5, size, true
	case '日', '天':
		return 6, size, true
	default:
		return 0, 0, false
	}
}

// specDayExpression 构造单日区间表述
func specDayExpression(day time.Time) *timeExpression {
	return &timeExpression{start: utils.DayStart(day), end: utils.DayEnd(day)}
}

// specSpanExpression 构造跨天区间表述
func specSpanExpression(firstDay, lastDay time.Time) *timeExpression {
	return &timeExpression{start: utils.DayStart(firstDay), end: utils.DayEnd(lastDay), span: true}
}
