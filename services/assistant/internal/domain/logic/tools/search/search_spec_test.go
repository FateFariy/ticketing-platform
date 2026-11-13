package search

import (
	"cmp"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// specTestNow 固定注入时钟：2026-07-01 10:00:00（周三，UTC+8）
func specTestNow() time.Time {
	return time.Date(2026, 7, 1, 10, 0, 0, 0, specZone)
}

// specTestTime 构造 2026 年指定日时分秒的 UTC+8 时间
func specTestTime(day, hour, minute, second int) time.Time {
	return time.Date(2026, 7, day, hour, minute, second, 0, specZone)
}

// specTestTimeText 把时间指针渲染为 YYYY-MM-DD HH:mm:ss，nil 渲染为空串
func specTestTimeText(value *time.Time) string {
	if value == nil {
		return ""
	}
	return utils.FormatDateTime(*value)
}

// specTestPriceText 把金额指针渲染为十进制字符串，nil 渲染为空串
func specTestPriceText(value *common.Decimal) string {
	if value == nil {
		return ""
	}
	return value.String()
}

// specTestTagText 把标签列表渲染为「kind:value/polarity/source」，便于整体比较
func specTestTagText(tags []vo.TagCondition) []string {
	texts := make([]string, 0, len(tags))
	for _, tag := range tags {
		texts = append(texts, string(tag.Kind)+":"+tag.Value+"/"+string(tag.Polarity)+"/"+string(tag.Source))
	}
	return texts
}

// specTestInclude 构造基线包含型标签
func specTestInclude(kind enum.TagKind, value string, source enum.TagSource) vo.TagCondition {
	return vo.TagCondition{
		TagInput: vo.TagInput{Kind: kind, Value: value, Polarity: enum.TagPolarityInclude},
		Source:   source,
	}
}

// specTestExclude 构造基线排除型标签
func specTestExclude(kind enum.TagKind, value string, source enum.TagSource) vo.TagCondition {
	return vo.TagCondition{
		TagInput: vo.TagInput{Kind: kind, Value: value, Polarity: enum.TagPolarityExclude},
		Source:   source,
	}
}

// specTestAssertTags 断言标签渲染结果一致
func specTestAssertTags(t *testing.T, got, want []vo.TagCondition) {
	t.Helper()
	gotText, wantText := specTestTagText(got), specTestTagText(want)
	if len(gotText) != len(wantText) {
		t.Fatalf("标签条数不符: got %v, want %v", gotText, wantText)
	}
	for i := range wantText {
		if gotText[i] != wantText[i] {
			t.Fatalf("第 %d 个标签不符: got %v, want %v", i, gotText, wantText)
		}
	}
}

// TestBuildSpec_BaselineMerge 覆盖「本轮显式 > 基线」的字段级合并
func TestBuildSpec_BaselineMerge(t *testing.T) {
	from, to := specTestTime(3, 0, 0, 0), specTestTime(5, 23, 59, 59)
	baselinePrice := common.RequireFromString("500")
	baseline := &vo.SearchSpec{
		Query:    "话剧",
		City:     "上海",
		Tags:     []vo.TagCondition{specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation)},
		DateFrom: &from,
		DateTo:   &to,
		PriceMax: &baselinePrice,
	}
	original := *baseline
	originalTags := append([]vo.TagCondition(nil), baseline.Tags...)

	t.Run("收窄保留基线的城市与时间窗", func(t *testing.T) {
		in := &vo.SearchInput{PriceMax: "300"}
		spec, _, err := BuildSpec(in, baseline, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.Query != "话剧" || spec.City != "上海" {
			t.Fatalf("基线字段未沿用: %+v", spec)
		}
		if got := specTestTimeText(spec.DateFrom); got != "2026-07-03 00:00:00" {
			t.Fatalf("时间窗下界未沿用: %q", got)
		}
		if got := specTestTimeText(spec.DateTo); got != "2026-07-05 23:59:59" {
			t.Fatalf("时间窗上界未沿用: %q", got)
		}
		if got := specTestPriceText(spec.PriceMax); got != "300" {
			t.Fatalf("本轮预算未生效: %q", got)
		}
		if baseline.Query != original.Query || baseline.City != original.City {
			t.Fatalf("基线被修改: %+v", baseline)
		}
		if specTestTimeText(baseline.DateFrom) != "2026-07-03 00:00:00" {
			t.Fatalf("基线时间被修改: %v", baseline.DateFrom)
		}
		if !reflect.DeepEqual(baseline.Tags, originalTags) {
			t.Fatalf("基线标签被修改: %v", baseline.Tags)
		}
	})

	t.Run("本轮显式覆盖城市检索词", func(t *testing.T) {
		in := &vo.SearchInput{Query: " 演唱会 ", City: "北京"}
		spec, _, err := BuildSpec(in, baseline, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.Query != "演唱会" || spec.City != "北京" {
			t.Fatalf("本轮字段未覆盖: %+v", spec)
		}
		if got := specTestPriceText(spec.PriceMax); got != "500" {
			t.Fatalf("本轮未给预算应沿用基线: %q", got)
		}
	})

	t.Run("零值入参全部沿用基线", func(t *testing.T) {
		spec, _, err := BuildSpec(nil, baseline, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.Query != "话剧" || spec.City != "上海" {
			t.Fatalf("基线字段未沿用: %+v", spec)
		}
		if specTestTimeText(spec.DateFrom) != "2026-07-03 00:00:00" || specTestTimeText(spec.DateTo) != "2026-07-05 23:59:59" {
			t.Fatalf("基线时间窗未沿用: %v~%v", spec.DateFrom, spec.DateTo)
		}
		for _, item := range []struct {
			name   string
			shared bool
		}{
			{name: "时间窗下界", shared: spec.DateFrom == baseline.DateFrom},
			{name: "时间窗上界", shared: spec.DateTo == baseline.DateTo},
			{name: "预算上限", shared: spec.PriceMax == baseline.PriceMax},
		} {
			t.Run(item.name, func(t *testing.T) {
				if item.shared {
					t.Fatalf("指针不应与基线共享")
				}
			})
		}
	})

	t.Run("基线为 nil 时只用本轮", func(t *testing.T) {
		spec, _, err := BuildSpec(&vo.SearchInput{City: "广州"}, nil, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.City != "广州" || spec.DateFrom != nil || spec.DateTo != nil || spec.PriceMax != nil {
			t.Fatalf("空基线合成结果不符: %+v", spec)
		}
	})
}

// TestBuildSpec_Exclude 覆盖排除条件不延续：基线 exclude 标签与 excludeProgramIds 一律丢弃
func TestBuildSpec_Exclude(t *testing.T) {
	baseline := &vo.SearchSpec{
		City: "上海",
		Tags: []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			specTestExclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
			specTestExclude(enum.TagKindArtist, "某乐队", enum.TagSourceMemory),
		},
		ExcludeProgramIds: []int64{9},
	}

	spec, _, err := BuildSpec(nil, baseline, nil, specTestNow())
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	specTestAssertTags(t, spec.Tags, []vo.TagCondition{specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation)})
	if len(spec.ExcludeProgramIds) != 0 {
		t.Fatalf("基线排除节目不应延续: %v", spec.ExcludeProgramIds)
	}

	spec, _, err = BuildSpec(&vo.SearchInput{
		Tags:              []vo.TagInput{{Kind: enum.TagKindVenue, Value: "上海大剧院", Polarity: enum.TagPolarityExclude}},
		ExcludeProgramIds: []int64{1, 2},
	}, baseline, nil, specTestNow())
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	specTestAssertTags(t, spec.Tags, []vo.TagCondition{
		specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
		specTestExclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
	})
	if !reflect.DeepEqual(spec.ExcludeProgramIds, []int64{1, 2}) {
		t.Fatalf("排除节目应只取本轮: %v", spec.ExcludeProgramIds)
	}
}

// TestBuildSpec_Tags 覆盖同 (kind,value) 覆盖极性与来源、conversation 优先与同轮后者胜出
func TestBuildSpec_Tags(t *testing.T) {
	baseline := &vo.SearchSpec{Tags: []vo.TagCondition{
		specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
		specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
	}}

	t.Run("同键覆盖极性与来源", func(t *testing.T) {
		spec, _, err := BuildSpec(&vo.SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindVenue, Value: " 上海大剧院 ", Polarity: enum.TagPolarityExclude},
		}}, baseline, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			specTestExclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
		})
	})

	t.Run("值忽略大小写与空白比较", func(t *testing.T) {
		spec, _, err := BuildSpec(&vo.SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: " 悬疑 ", Polarity: enum.TagPolarityInclude},
		}}, baseline, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
		})
	})

	t.Run("同轮同键以最后一次表述为准", func(t *testing.T) {
		spec, _, err := BuildSpec(&vo.SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindArtist, Value: "A", Polarity: enum.TagPolarityInclude},
			{Kind: enum.TagKindArtist, Value: "a", Polarity: enum.TagPolarityExclude},
		}}, nil, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestExclude(enum.TagKindArtist, "a", enum.TagSourceConversation),
		})
	})

	t.Run("基线 exclude 一律丢弃", func(t *testing.T) {
		spec, _, err := BuildSpec(nil, &vo.SearchSpec{Tags: []vo.TagCondition{
			specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
		}}, nil, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if len(spec.Tags) != 0 {
			t.Fatalf("基线 exclude 不应保留: %v", specTestTagText(spec.Tags))
		}
	})
}

// TestBuildSpec_Memory 覆盖记忆投影边界：genre/venue 正向补空、artist 正向只入规格供排序、负向一律补 exclude
func TestBuildSpec_Memory(t *testing.T) {
	memory := []vo.TagCondition{
		specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceMemory),
		specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
		specTestInclude(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
		specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceMemory),
	}
	original := append([]vo.TagCondition(nil), memory...)

	t.Run("本轮与基线均无类型时补入记忆", func(t *testing.T) {
		spec, _, err := BuildSpec(&vo.SearchInput{City: "上海"}, &vo.SearchSpec{City: "上海"}, memory, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceMemory),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
			specTestInclude(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
			specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceMemory),
		})
		if !reflect.DeepEqual(memory, original) {
			t.Fatalf("记忆入参被修改: %v", memory)
		}
	})

	t.Run("已有同维度 include 标签时不补", func(t *testing.T) {
		baseline := &vo.SearchSpec{Tags: []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "话剧", enum.TagSourceConversation),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
		}}
		spec, _, err := BuildSpec(nil, baseline, memory, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "话剧", enum.TagSourceConversation),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
			specTestInclude(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
			specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceMemory),
		})
	})

	t.Run("本轮 exclude 不阻止同维度记忆补空", func(t *testing.T) {
		spec, _, err := BuildSpec(&vo.SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: "恐怖", Polarity: enum.TagPolarityExclude},
		}}, nil, memory, specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceMemory),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
			specTestInclude(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
		})
	})
}

// TestBuildSpec_Invalid 覆盖非法时间降级为丢弃约束、非法金额仍返回错误
func TestBuildSpec_Invalid(t *testing.T) {
	t.Run("非法时间表述丢弃时间窗", func(t *testing.T) {
		spec, dropped, err := BuildSpec(&vo.SearchInput{DateFrom: "下个月"}, nil, nil, specTestNow())
		if err != nil {
			t.Fatalf("时间无法解析不应返回错误: %v", err)
		}
		if spec.DateFrom != nil || spec.DateTo != nil {
			t.Fatalf("丢弃的时间窗不得生效: %v~%v", spec.DateFrom, spec.DateTo)
		}
		if len(dropped) != 1 || dropped[0] != enum.SlotTimePref {
			t.Fatalf("应丢弃 time_pref: %+v", dropped)
		}
	})

	t.Run("非法日期同样丢弃时间窗", func(t *testing.T) {
		baselineFrom := specTestTime(3, 0, 0, 0)
		baseline := &vo.SearchSpec{DateFrom: &baselineFrom}
		spec, dropped, err := BuildSpec(&vo.SearchInput{DateTo: "2026-13-01"}, baseline, nil, specTestNow())
		if err != nil {
			t.Fatalf("时间无法解析不应返回错误: %v", err)
		}
		if spec.DateFrom != nil || spec.DateTo != nil {
			t.Fatalf("本轮时间解析失败不得沿用基线时间窗: %v~%v", spec.DateFrom, spec.DateTo)
		}
		if len(dropped) != 1 || dropped[0] != enum.SlotTimePref {
			t.Fatalf("应丢弃 time_pref: %+v", dropped)
		}
	})

	for _, in := range []*vo.SearchInput{{PriceMax: "三百"}, {PriceMax: "-1"}} {
		if _, _, err := BuildSpec(in, nil, nil, specTestNow()); !errors.Is(err, common.ErrInvalidParam) {
			t.Fatalf("非法金额应返回 ErrInvalidParam: got %v", err)
		}
	}
}

// TestBuildSpec_RelativeTime 覆盖相对表述经 BuildSpec 转为绝对时间窗
func TestBuildSpec_RelativeTime(t *testing.T) {
	spec, _, err := BuildSpec(&vo.SearchInput{DateFrom: "本周末"}, nil, nil, specTestNow())
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	if got := specTestTimeText(spec.DateFrom); got != "2026-07-04 00:00:00" {
		t.Fatalf("本周末下界不符: %q", got)
	}
	if got := specTestTimeText(spec.DateTo); got != "2026-07-05 23:59:59" {
		t.Fatalf("本周末上界不符: %q", got)
	}

	spec, _, err = BuildSpec(&vo.SearchInput{DateFrom: "明天", DateTo: "下周六下午6点以后"}, nil, nil, specTestNow())
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	if got := specTestTimeText(spec.DateFrom); got != "2026-07-02 00:00:00" {
		t.Fatalf("明天表述不符: %q", got)
	}
	if got := specTestTimeText(spec.DateTo); got != "2026-07-11 18:00:00" {
		t.Fatalf("下周六下午6点以后表述不符: %q", got)
	}
}

// TestParseTimeWindow 表驱动覆盖支持的时间表述与无法解析的表述
func TestParseTimeWindow(t *testing.T) {
	now := specTestNow()
	cases := []struct {
		name     string
		from     string
		to       string
		wantFrom string
		wantTo   string
		wantErr  bool
	}{
		{name: "两端空串不限时间"},
		{name: "绝对日期作下界", from: "2026-07-04", wantFrom: "2026-07-04 00:00:00"},
		{name: "绝对日期作上界", to: "2026-07-04", wantTo: "2026-07-04 23:59:59"},
		{name: "绝对时刻", from: "2026-07-04 18:00:00", wantFrom: "2026-07-04 18:00:00"},
		{name: "绝对时刻作上界", to: "2026-07-04 18:00:00", wantTo: "2026-07-04 18:00:00"},
		{name: "今天", from: "今天", wantFrom: "2026-07-01 00:00:00"},
		{name: "明天作上界", to: "明天", wantTo: "2026-07-02 23:59:59"},
		{name: "后天", from: "后天", wantFrom: "2026-07-03 00:00:00"},
		{name: "本周末作下界补齐上界", from: "本周末", wantFrom: "2026-07-04 00:00:00", wantTo: "2026-07-05 23:59:59"},
		{name: "这周末作上界补齐下界", to: "这周末", wantFrom: "2026-07-04 00:00:00", wantTo: "2026-07-05 23:59:59"},
		{name: "下周末", from: "下周末", wantFrom: "2026-07-11 00:00:00", wantTo: "2026-07-12 23:59:59"},
		{name: "本周整周", from: "本周", wantFrom: "2026-06-29 00:00:00", wantTo: "2026-07-05 23:59:59"},
		{name: "下周整周", from: "下周", wantFrom: "2026-07-06 00:00:00", wantTo: "2026-07-12 23:59:59"},
		{name: "周X 落本周", from: "周六", wantFrom: "2026-07-04 00:00:00"},
		{name: "星期X 落本周", from: "星期三", wantFrom: "2026-07-01 00:00:00"},
		{name: "周日", from: "周日", wantFrom: "2026-07-05 00:00:00"},
		{name: "下周X", from: "下周六", wantFrom: "2026-07-11 00:00:00"},
		{name: "下周X", from: "下星期二", wantFrom: "2026-07-07 00:00:00"},
		{name: "X点以后", from: "下周六下午6点以后", wantFrom: "2026-07-11 18:00:00"},
		{name: "凌晨时段", from: "明天凌晨", wantFrom: "2026-07-02 00:00:00", wantTo: "2026-07-02 05:59:59"},
		{name: "早上时段", from: "明天早上", wantFrom: "2026-07-02 06:00:00", wantTo: "2026-07-02 07:59:59"},
		{name: "上午时段", from: "本周六上午", wantFrom: "2026-07-04 08:00:00", wantTo: "2026-07-04 11:59:59"},
		{name: "中午时段", from: "明天中午", wantFrom: "2026-07-02 12:00:00", wantTo: "2026-07-02 13:59:59"},
		{name: "下午时段", from: "明天下午", wantFrom: "2026-07-02 14:00:00", wantTo: "2026-07-02 17:59:59"},
		{name: "晚上时段", from: "明天晚上", wantFrom: "2026-07-02 18:00:00", wantTo: "2026-07-02 23:59:59"},
		{name: "傍晚时段", from: "明天傍晚", wantFrom: "2026-07-02 18:00:00", wantTo: "2026-07-02 23:59:59"},
		{name: "带时分的具体时刻", from: "本周六上午10点", wantFrom: "2026-07-04 10:00:00"},
		{name: "无法识别的月份表述", from: "下个月", wantErr: true},
		{name: "非法日期", from: "2026-13-01", wantErr: true},
		{name: "非法时刻", from: "2026-07-04 25:00:00", wantErr: true},
		{name: "无法识别的时段表述", from: "周六深夜", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			from, to, err := parseTimeWindow(tc.from, tc.to, now)
			if tc.wantErr {
				if !errors.Is(err, errUnparseableTime) {
					t.Fatalf("错误哨兵不符: got %v, want %v", err, errUnparseableTime)
				}
				return
			}
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if got := specTestTimeText(from); got != tc.wantFrom {
				t.Fatalf("下界不符: got %q, want %q", got, tc.wantFrom)
			}
			if got := specTestTimeText(to); got != tc.wantTo {
				t.Fatalf("上界不符: got %q, want %q", got, tc.wantTo)
			}
			if tc.wantFrom != "" && tc.wantTo != "" {
				if cmp.Compare(specTestTimeText(from), specTestTimeText(to)) > 0 {
					t.Fatalf("时间窗倒置: %v > %v", from, to)
				}
			}
		})
	}
}
