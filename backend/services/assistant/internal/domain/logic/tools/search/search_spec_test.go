package search

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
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

// specTestConversation 测试会话 ID：基线按该键预置与读取
const specTestConversation = "conv-spec"

// specTestUser 测试用户 ID：记忆按该用户读取
const specTestUser int64 = 2026

// fakeAppliedSpecStore 生效规格存储替身：按会话预置基线并记录写回
type fakeAppliedSpecStore struct {
	specs map[string]*vo.AppliedSpec // 会话 ID → 生效规格
}

var _ adapter.AppliedSpecStore = (*fakeAppliedSpecStore)(nil)

// Load 返回预置基线，未预置的会话返回 nil
func (s *fakeAppliedSpecStore) Load(_ context.Context, conversationId string) *vo.AppliedSpec {
	return s.specs[conversationId]
}

// Save 记录写回的基线
func (s *fakeAppliedSpecStore) Save(_ context.Context, conversationId string, spec *vo.AppliedSpec) {
	if s.specs == nil {
		s.specs = make(map[string]*vo.AppliedSpec)
	}
	s.specs[conversationId] = spec
}

// fakePreferenceReader 记忆读取替身：返回预置标签，不提供注入块
type fakePreferenceReader struct {
	tags []vo.TagCondition // 预置记忆标签
}

var _ memory.PreferenceReader = (*fakePreferenceReader)(nil)

// Recall 测试不涉及注入块
func (r *fakePreferenceReader) Recall(context.Context, int64) string { return "" }

// Tags 返回预置记忆标签
func (r *fakePreferenceReader) Tags(context.Context, int64) []vo.TagCondition { return r.tags }

// specTestInput 返回带测试会话与用户标识的检索入参，保证装配器能读取端口数据
func specTestInput(in *SearchInput) *SearchInput {
	if in == nil {
		in = &SearchInput{}
	}
	in.ConversationId, in.UserId = specTestConversation, specTestUser
	return in
}

// specTestAssembler 构造注入预置基线与记忆的装配器，并返回存储替身供基线断言；nil 入参表示该端口无数据
func specTestAssembler(baseline *SearchSpec, memoryTags []vo.TagCondition,
	normalizer adapter.TagNormalizer) (*SpecAssembler, *fakeAppliedSpecStore) {
	store := &fakeAppliedSpecStore{specs: make(map[string]*vo.AppliedSpec)}
	if baseline != nil {
		store.specs[specTestConversation] = baseline.ToApplied(specTestNow())
	}
	var reader memory.PreferenceReader
	if memoryTags != nil {
		reader = &fakePreferenceReader{tags: memoryTags}
	}
	return NewSpecAssembler(store, reader, normalizer), store
}

// buildSpec 通过装配器与端口替身装配规格
func buildSpec(in *SearchInput, baseline *SearchSpec, memoryTags []vo.TagCondition,
	normalizer adapter.TagNormalizer) (*SearchSpec, []enum.Slot, error) {
	assembler, _ := specTestAssembler(baseline, memoryTags, normalizer)
	result, err := assembler.Build(context.Background(), specTestInput(in), specTestNow())
	if err != nil {
		return nil, nil, err
	}
	return result.Spec, result.Dropped, nil
}

// specTestNormalizeRequest 单次批量归一入参
type specTestNormalizeRequest struct {
	items []*vo.TagNormalizeItem // 单次归一的多组入参
}

// specTestNormalizer 标签归一替身：按取值回填候选，可指定失败维度
type specTestNormalizer struct {
	candidates map[string][]string   // 取值 → 候选
	failing    map[enum.TagKind]bool // 维度 → 归一不可用
	requests   []specTestNormalizeRequest
}

var _ adapter.TagNormalizer = (*specTestNormalizer)(nil)

// NormalizeTags 记录多组入参并按取值回填候选，失败维度只标记该组 Err
func (n *specTestNormalizer) NormalizeTags(_ context.Context,
	items []*vo.TagNormalizeItem) ([]*vo.TagNormalizeItemResult, error) {
	snapshot := make([]*vo.TagNormalizeItem, 0, len(items))
	for _, item := range items {
		snapshot = append(snapshot, &vo.TagNormalizeItem{
			Kind:   item.Kind,
			Values: append([]string(nil), item.Values...),
		})
	}
	n.requests = append(n.requests, specTestNormalizeRequest{items: snapshot})
	results := make([]*vo.TagNormalizeItemResult, 0, len(items))
	for _, item := range items {
		result := &vo.TagNormalizeItemResult{Kind: item.Kind}
		if n.failing[item.Kind] {
			result.Err = "归一不可用"
		} else {
			for _, value := range item.Values {
				result.Candidates = append(result.Candidates, n.candidates[value])
			}
		}
		results = append(results, result)
	}
	return results, nil
}

// TestSpecAssembler_BuildBaselineMerge 覆盖「本轮显式 > 基线」的字段级合并
func TestSpecAssembler_BuildBaselineMerge(t *testing.T) {
	from, to := specTestTime(3, 0, 0, 0), specTestTime(5, 23, 59, 59)
	baselinePrice := common.RequireFromString("500")
	baseline := &SearchSpec{
		Query:    "话剧",
		City:     "上海",
		Tags:     []vo.TagCondition{specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation)},
		DateFrom: &from,
		DateTo:   &to,
		PriceMax: &baselinePrice,
	}
	t.Run("收窄保留基线的城市与时间窗", func(t *testing.T) {
		in := &SearchInput{PriceMax: "300"}
		assembler, store := specTestAssembler(baseline, nil, nil)
		stored := store.specs[specTestConversation]
		result, err := assembler.Build(context.Background(), specTestInput(in), specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		spec := result.Spec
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
		if stored.Spec.Query != "话剧" || stored.Spec.City != "上海" ||
			stored.Spec.DateFrom != "2026-07-03 00:00:00" || stored.Spec.PriceMax != "500" {
			t.Fatalf("存储基线被修改: %+v", stored.Spec)
		}
		if stored.Spec.Tags[0].MatchValue != "" {
			t.Fatalf("存储基线标签被写入匹配值: %+v", stored.Spec.Tags[0])
		}
	})

	t.Run("本轮显式覆盖城市检索词", func(t *testing.T) {
		in := &SearchInput{Query: " 演唱会 ", City: "北京"}
		spec, _, err := buildSpec(in, baseline, nil, nil)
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
		spec, _, err := buildSpec(nil, baseline, nil, nil)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.Query != "话剧" || spec.City != "上海" {
			t.Fatalf("基线字段未沿用: %+v", spec)
		}
		if specTestTimeText(spec.DateFrom) != "2026-07-03 00:00:00" || specTestTimeText(spec.DateTo) != "2026-07-05 23:59:59" {
			t.Fatalf("基线时间窗未沿用: %v~%v", spec.DateFrom, spec.DateTo)
		}
		if spec.PriceMax == nil || spec.PriceMax.String() != "500" {
			t.Fatalf("预算上限未沿用: %v", spec.PriceMax)
		}
	})

	t.Run("基线为 nil 时只用本轮", func(t *testing.T) {
		spec, _, err := buildSpec(&SearchInput{City: "广州"}, nil, nil, nil)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.City != "广州" || spec.DateFrom != nil || spec.DateTo != nil || spec.PriceMax != nil {
			t.Fatalf("空基线合成结果不符: %+v", spec)
		}
	})
}

// TestSpecAssembler_BuildExclude 覆盖排除条件不延续：基线 exclude 标签与 excludeProgramIds 一律丢弃
func TestSpecAssembler_BuildExclude(t *testing.T) {
	baseline := &SearchSpec{
		City: "上海",
		Tags: []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			specTestExclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
			specTestExclude(enum.TagKindArtist, "某乐队", enum.TagSourceMemory),
		},
		ExcludeProgramIds: []int64{9},
	}

	spec, _, err := buildSpec(nil, baseline, nil, nil)
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	specTestAssertTags(t, spec.Tags, []vo.TagCondition{specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation)})
	if len(spec.ExcludeProgramIds) != 0 {
		t.Fatalf("基线排除节目不应延续: %v", spec.ExcludeProgramIds)
	}

	spec, _, err = buildSpec(&SearchInput{
		Tags:              []vo.TagInput{{Kind: enum.TagKindVenue, Value: "上海大剧院", Polarity: enum.TagPolarityExclude}},
		ExcludeProgramIds: []int64{1, 2},
	}, baseline, nil, nil)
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

// TestSpecAssembler_BuildTags 覆盖同 (kind,value) 覆盖极性与来源、conversation 优先与同轮后者胜出
func TestSpecAssembler_BuildTags(t *testing.T) {
	baseline := &SearchSpec{Tags: []vo.TagCondition{
		specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
		specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
	}}

	t.Run("同键覆盖极性与来源", func(t *testing.T) {
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindVenue, Value: " 上海大剧院 ", Polarity: enum.TagPolarityExclude},
		}}, baseline, nil, nil)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			specTestExclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
		})
	})

	t.Run("值忽略大小写与空白比较", func(t *testing.T) {
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: " 悬疑 ", Polarity: enum.TagPolarityInclude},
		}}, baseline, nil, nil)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceConversation),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
		})
	})

	t.Run("同轮同键以最后一次表述为准", func(t *testing.T) {
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindArtist, Value: "A", Polarity: enum.TagPolarityInclude},
			{Kind: enum.TagKindArtist, Value: "a", Polarity: enum.TagPolarityExclude},
		}}, nil, nil, nil)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		specTestAssertTags(t, spec.Tags, []vo.TagCondition{
			specTestExclude(enum.TagKindArtist, "a", enum.TagSourceConversation),
		})
	})

	t.Run("基线 exclude 一律丢弃", func(t *testing.T) {
		spec, _, err := buildSpec(nil, &SearchSpec{Tags: []vo.TagCondition{
			specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceConversation),
		}}, nil, nil)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if len(spec.Tags) != 0 {
			t.Fatalf("基线 exclude 不应保留: %v", specTestTagText(spec.Tags))
		}
	})
}

// TestSpecAssembler_BuildMemory 覆盖记忆投影边界：genre/venue 正向补空、artist 正向只入规格供排序、负向一律补 exclude
func TestSpecAssembler_BuildMemory(t *testing.T) {
	memory := []vo.TagCondition{
		specTestInclude(enum.TagKindGenre, "悬疑", enum.TagSourceMemory),
		specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceMemory),
		specTestInclude(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory),
		specTestExclude(enum.TagKindGenre, "恐怖", enum.TagSourceMemory),
	}
	original := append([]vo.TagCondition(nil), memory...)

	t.Run("本轮与基线均无类型时补入记忆", func(t *testing.T) {
		spec, _, err := buildSpec(&SearchInput{City: "上海"}, &SearchSpec{City: "上海"}, memory, nil)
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
		baseline := &SearchSpec{Tags: []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "话剧", enum.TagSourceConversation),
			specTestInclude(enum.TagKindVenue, "上海大剧院", enum.TagSourceConversation),
		}}
		spec, _, err := buildSpec(nil, baseline, memory, nil)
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
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: "恐怖", Polarity: enum.TagPolarityExclude},
		}}, nil, memory, nil)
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

// TestSpecAssembler_BuildInvalid 覆盖非法时间降级为丢弃约束、非法金额仍返回错误
func TestSpecAssembler_BuildInvalid(t *testing.T) {
	t.Run("非法时间表述丢弃时间窗", func(t *testing.T) {
		spec, dropped, err := buildSpec(&SearchInput{DateFrom: "下个月"}, nil, nil, nil)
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
		baseline := &SearchSpec{DateFrom: &baselineFrom}
		spec, dropped, err := buildSpec(&SearchInput{DateTo: "2026-13-01"}, baseline, nil, nil)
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

	for _, in := range []*SearchInput{{PriceMax: "三百"}, {PriceMax: "-1"}} {
		if _, _, err := buildSpec(in, nil, nil, nil); !errors.Is(err, common.ErrInvalidParam) {
			t.Fatalf("非法金额应返回 ErrInvalidParam: got %v", err)
		}
	}
}

// TestSpecAssembler_BuildRelativeTime 覆盖相对表述经 SpecAssembler.Build 转为绝对时间窗
func TestSpecAssembler_BuildRelativeTime(t *testing.T) {
	spec, _, err := buildSpec(&SearchInput{DateFrom: "本周末"}, nil, nil, nil)
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	if got := specTestTimeText(spec.DateFrom); got != "2026-07-04 00:00:00" {
		t.Fatalf("本周末下界不符: %q", got)
	}
	if got := specTestTimeText(spec.DateTo); got != "2026-07-05 23:59:59" {
		t.Fatalf("本周末上界不符: %q", got)
	}

	spec, _, err = buildSpec(&SearchInput{DateFrom: "明天", DateTo: "下周六下午6点以后"}, nil, nil, nil)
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

// TestSpecAssembler_BuildNormalize 覆盖检索入口归一的四类分支：本轮改写、基线改写、零候选保留、报错降级
func TestSpecAssembler_BuildNormalize(t *testing.T) {
	t.Run("本轮不规范取值被改写", func(t *testing.T) {
		normalizer := &specTestNormalizer{candidates: map[string][]string{"悬疑剧": {"悬疑"}}}
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: " 悬疑剧 ", Polarity: enum.TagPolarityInclude},
		}}, nil, nil, normalizer)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		tag := spec.Tags[0]
		if tag.Value != "悬疑剧" || tag.Match() != "悬疑" || tag.MatchValue != "悬疑" {
			t.Fatalf("应保留原话并写入匹配值: %+v", tag)
		}
		if len(normalizer.requests) != 1 || len(normalizer.requests[0].items) != 1 ||
			normalizer.requests[0].items[0].Kind != enum.TagKindGenre ||
			!reflect.DeepEqual(normalizer.requests[0].items[0].Values, []string{"悬疑剧"}) {
			t.Fatalf("标签归一应一次请求带上全部维度: %+v", normalizer.requests)
		}
	})

	t.Run("基线不规范取值同样被改写", func(t *testing.T) {
		normalizer := &specTestNormalizer{candidates: map[string][]string{"悬疑剧": {"悬疑"}}}
		baseline := &SearchSpec{Tags: []vo.TagCondition{
			specTestInclude(enum.TagKindGenre, "悬疑剧", enum.TagSourceConversation),
		}}
		assembler, store := specTestAssembler(baseline, nil, normalizer)
		stored := store.specs[specTestConversation]
		result, err := assembler.Build(context.Background(), specTestInput(nil), specTestNow())
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if len(result.Spec.Tags) != 1 || result.Spec.Tags[0].Value != "悬疑剧" || result.Spec.Tags[0].Match() != "悬疑" {
			t.Fatalf("基线标签应被改写匹配值并保留原话: %v", specTestTagText(result.Spec.Tags))
		}
		if stored.Spec.Tags[0].MatchValue != "" {
			t.Fatalf("存储基线不应被写入匹配值: %+v", stored.Spec.Tags[0])
		}
	})

	t.Run("零候选保留原值", func(t *testing.T) {
		normalizer := &specTestNormalizer{}
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: "即兴剧", Polarity: enum.TagPolarityInclude},
		}}, nil, nil, normalizer)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		tag := spec.Tags[0]
		if tag.Value != "即兴剧" || tag.MatchValue != "" || tag.Match() != "即兴剧" {
			t.Fatalf("零候选应保留原值并回退原话匹配: %+v", tag)
		}
	})

	t.Run("归一报错降级不阻断", func(t *testing.T) {
		normalizer := &specTestNormalizer{
			candidates: map[string][]string{"悬疑剧": {"悬疑"}, "大剧院": {"上海大剧院"}},
			failing:    map[enum.TagKind]bool{enum.TagKindGenre: true},
		}
		spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
			{Kind: enum.TagKindGenre, Value: "悬疑剧", Polarity: enum.TagPolarityInclude},
			{Kind: enum.TagKindVenue, Value: "大剧院", Polarity: enum.TagPolarityInclude},
		}}, nil, nil, normalizer)
		if err != nil {
			t.Fatalf("归一失败不应返回错误: %v", err)
		}
		if spec.Tags[0].Match() != "悬疑剧" {
			t.Fatalf("失败维度应按原值继续: %+v", spec.Tags[0])
		}
		if spec.Tags[1].Match() != "上海大剧院" {
			t.Fatalf("其他维度应不受影响: %+v", spec.Tags[1])
		}
	})
}

// TestSpecAssembler_BuildMergeByMatchValue 断言原话不同但规范值相同的标签按规范值合并，且保留本轮原话
func TestSpecAssembler_BuildMergeByMatchValue(t *testing.T) {
	normalizer := &specTestNormalizer{candidates: map[string][]string{
		"悬疑剧": {"悬疑"},
		"悬疑":  {"悬疑"},
	}}
	baseline := &SearchSpec{Tags: []vo.TagCondition{
		specTestInclude(enum.TagKindGenre, "悬疑剧", enum.TagSourceConversation),
	}}
	spec, _, err := buildSpec(&SearchInput{Tags: []vo.TagInput{
		{Kind: enum.TagKindGenre, Value: "悬疑", Polarity: enum.TagPolarityInclude},
	}}, baseline, nil, normalizer)
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	if len(spec.Tags) != 1 {
		t.Fatalf("同一规范值应合并为一条: %v", specTestTagText(spec.Tags))
	}
	if spec.Tags[0].Value != "悬疑" || spec.Tags[0].Match() != "悬疑" {
		t.Fatalf("合并后应保留本轮原话: %+v", spec.Tags[0])
	}
}

// TestSpecAssembler_BuildCityMatch 覆盖城市归一与零候选两条分支
func TestSpecAssembler_BuildCityMatch(t *testing.T) {
	t.Run("行政区写法归一", func(t *testing.T) {
		normalizer := &specTestNormalizer{candidates: map[string][]string{"上海市": {"上海"}}}
		spec, _, err := buildSpec(&SearchInput{City: "上海市"}, nil, nil, normalizer)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.City != "上海市" || spec.CityMatch != "上海" || spec.QueryCity() != "上海" {
			t.Fatalf("城市应保留原话并用规范值检索: city=%q match=%q", spec.City, spec.CityMatch)
		}
		if len(normalizer.requests) != 1 || len(normalizer.requests[0].items) != 1 ||
			normalizer.requests[0].items[0].Kind != enum.TagKindCity {
			t.Fatalf("城市应并入同一次归一请求: %+v", normalizer.requests)
		}
	})

	t.Run("城市无候选保留原值", func(t *testing.T) {
		normalizer := &specTestNormalizer{}
		spec, _, err := buildSpec(&SearchInput{City: "上海市"}, nil, nil, normalizer)
		if err != nil {
			t.Fatalf("合成规格失败: %v", err)
		}
		if spec.City != "上海市" || spec.CityMatch != "" || spec.QueryCity() != "上海市" {
			t.Fatalf("零候选应回退原话: city=%q match=%q", spec.City, spec.CityMatch)
		}
	})
}

// TestToApplied_StripsMatchValue 断言对外投影清空内部匹配值，只保留本轮与记忆原话
func TestToApplied_StripsMatchValue(t *testing.T) {
	normalizer := &specTestNormalizer{candidates: map[string][]string{
		"悬疑剧": {"悬疑"},
		"上海市": {"上海"},
	}}
	memory := []vo.TagCondition{specTestInclude(enum.TagKindArtist, "周杰伦", enum.TagSourceMemory)}
	spec, _, err := buildSpec(&SearchInput{
		City: "上海市",
		Tags: []vo.TagInput{{Kind: enum.TagKindGenre, Value: "悬疑剧", Polarity: enum.TagPolarityInclude}},
	}, nil, memory, normalizer)
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	if spec.CityMatch != "上海" || spec.Tags[0].Match() != "悬疑" {
		t.Fatalf("内部匹配值未生效: city=%q tag=%+v", spec.CityMatch, spec.Tags[0])
	}

	now := specTestNow()
	applied := spec.ToApplied(now)
	if applied.UpdatedAt != specTestTimeText(&now) {
		t.Fatalf("UpdatedAt 应取注入时钟: got %q want %q", applied.UpdatedAt, specTestTimeText(&now))
	}
	if applied.Spec.City != "上海市" {
		t.Fatalf("对外城市应保留原话: %q", applied.Spec.City)
	}
	if len(applied.Spec.Tags) != 2 {
		t.Fatalf("对外标签条数不符: %v", specTestTagText(applied.Spec.Tags))
	}
	for _, tag := range applied.Spec.Tags {
		if tag.MatchValue != "" {
			t.Fatalf("对外标签不应携带匹配值: %+v", tag)
		}
	}
	if applied.Spec.Tags[0].Value != "悬疑剧" || applied.Spec.Tags[1].Value != "周杰伦" {
		t.Fatalf("本轮与记忆原话都应保留: %v", specTestTagText(applied.Spec.Tags))
	}

	payload, err := json.Marshal(applied)
	if err != nil {
		t.Fatalf("序列化对外载荷失败: %v", err)
	}
	text := string(payload)
	if strings.Contains(text, `"悬疑"`) || strings.Contains(text, `"上海"`) {
		t.Fatalf("对外载荷不应出现规范值: %s", text)
	}
	if !strings.Contains(text, "悬疑剧") || !strings.Contains(text, "周杰伦") {
		t.Fatalf("对外载荷应保留原话: %s", text)
	}

	baseline := spec.ToBaseline(specTestNow())
	if len(baseline.Spec.Tags) != 1 || baseline.Spec.Tags[0].Value != "悬疑剧" || baseline.Spec.Tags[0].MatchValue != "" {
		t.Fatalf("基线应剔除记忆标签且剥离匹配值: %v", specTestTagText(baseline.Spec.Tags))
	}
}
