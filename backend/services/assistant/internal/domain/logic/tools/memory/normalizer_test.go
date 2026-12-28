package memory

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// TestNormalizeValues_BatchByKind 断言同维度一次批量归一，并覆盖有候选、正向零候选与负向保留原值
func TestNormalizeValues_BatchByKind(t *testing.T) {
	normalizer := &normalizerFake{candidates: map[string][]string{
		"恐怖片":   {"恐怖", "恐怖片"},
		"上海大剧院": {"上海大剧院"},
	}}
	drafts := []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "恐怖片"),
		testDraft(enum.SlotGenreAvoid, "相声"),
		testDraft(enum.SlotVenuePrefer, "上海大剧院"),
		testDraft(enum.SlotArtistAvoid, "五月天"),
	}
	subject := &PreferenceNormalizer{normalizer: normalizer}
	got, err := subject.normalizeValues(context.Background(), drafts)
	if err != nil {
		t.Fatalf("归一不应失败: %v", err)
	}
	want := []normalizeResult{
		{draft: drafts[0], candidates: []string{"恐怖", "恐怖片"}},
		{draft: drafts[1]},
		{draft: drafts[2], candidates: []string{"上海大剧院"}},
		{draft: drafts[3]},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("归一结果不符:\n got  %+v\n want %+v", got, want)
	}
	wantRequests := map[enum.TagKind][]string{
		enum.TagKindGenre:  {"恐怖片", "相声"},
		enum.TagKindVenue:  {"上海大剧院"},
		enum.TagKindArtist: {"五月天"},
	}
	if normalizer.calls != 1 || len(normalizer.requests) != 1 {
		t.Fatalf("多维度应一次归一: calls=%d requests=%+v", normalizer.calls, normalizer.requests)
	}
	gotRequests := make(map[enum.TagKind][]string, len(normalizer.requests[0]))
	for _, item := range normalizer.requests[0] {
		gotRequests[item.Kind] = item.Values
	}
	if !reflect.DeepEqual(gotRequests, wantRequests) {
		t.Fatalf("应按维度分组归一:\n got  %+v\n want %+v", gotRequests, wantRequests)
	}
}

// TestNormalizeValues_KindErrorFailsGroup 断言某维度报错时同维度全部标记失败且不影响其他维度
func TestNormalizeValues_KindErrorFailsGroup(t *testing.T) {
	normalizer := &normalizerFake{
		candidates: map[string][]string{"上海大剧院": {"上海大剧院"}},
		failing:    map[string]bool{"悬疑": true},
	}
	drafts := []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
		testDraft(enum.SlotGenreAvoid, "恐怖"),
		testDraft(enum.SlotVenuePrefer, "上海大剧院"),
	}
	subject := &PreferenceNormalizer{normalizer: normalizer}
	got, err := subject.normalizeValues(context.Background(), drafts)
	if err != nil {
		t.Fatalf("归一不应失败: %v", err)
	}
	want := []normalizeResult{
		{draft: drafts[0], failed: true},
		{draft: drafts[1], failed: true},
		{draft: drafts[2], candidates: []string{"上海大剧院"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("归一结果不符:\n got  %+v\n want %+v", got, want)
	}
}

// TestNormalizeValues_PortError 断言归一端口整体失败时返回整调用错误、无结果且不做归一化
func TestNormalizeValues_PortError(t *testing.T) {
	portErr := errors.New("program unavailable")
	normalizer := &normalizerFake{err: portErr}
	drafts := []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
		testDraft(enum.SlotVenuePrefer, "上海大剧院"),
	}
	subject := &PreferenceNormalizer{normalizer: normalizer}
	got, err := subject.normalizeValues(context.Background(), drafts)
	if !errors.Is(err, portErr) {
		t.Fatalf("端口失败应返回整调用错误: %v", err)
	}
	if got != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", got)
	}
	if normalizer.calls != 1 {
		t.Fatalf("应发起一次归一: calls=%d", normalizer.calls)
	}
}

// TestNormalizeValues_NilNormalizer 断言缺少归一端口时保留原值写入且不发起归一
func TestNormalizeValues_NilNormalizer(t *testing.T) {
	drafts := []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
		testDraft(enum.SlotArtistAvoid, "五月天"),
	}
	subject := &PreferenceNormalizer{}
	got, err := subject.normalizeValues(context.Background(), drafts)
	if err != nil {
		t.Fatalf("归一不应失败: %v", err)
	}
	want := []normalizeResult{
		{draft: drafts[0], candidates: []string{"悬疑"}},
		{draft: drafts[1], candidates: []string{"五月天"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("缺少归一端口应保留原值: %+v", got)
	}
}

// TestNormalizeValues_PlaceholderAndBatch 断言统一入口与入参等长、空值与越界槽位占位，且只对有效项按维度批量归一
func TestNormalizeValues_PlaceholderAndBatch(t *testing.T) {
	normalizer := &normalizerFake{candidates: map[string][]string{"悬疑": {"悬疑"}}}
	drafts := []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
		testDraft(enum.SlotGenrePrefer, ""),
		testDraft(enum.SlotCity, "上海"),
		testDraft(enum.SlotGenreAvoid, "悬疑"),
	}
	subject := &PreferenceNormalizer{normalizer: normalizer}
	got, err := subject.normalizeValues(context.Background(), drafts)
	if err != nil {
		t.Fatalf("归一不应失败: %v", err)
	}
	if len(got) != len(drafts) {
		t.Fatalf("归一结果应与入参等长: got %d, want %d", len(got), len(drafts))
	}
	if got[0].draft != drafts[0] || !reflect.DeepEqual(got[0].candidates, []string{"悬疑"}) || got[0].failed {
		t.Fatalf("有效项应回填候选: %+v", got[0])
	}
	if got[3].draft != drafts[3] || !reflect.DeepEqual(got[3].candidates, []string{"悬疑"}) {
		t.Fatalf("同维度有效项应共享归一候选: %+v", got[3])
	}
	for _, i := range []int{1, 2} {
		if got[i].draft != drafts[i] || got[i].candidates != nil || got[i].failed {
			t.Fatalf("第 %d 项应占位且未归一: %+v", i, got[i])
		}
	}
	want := [][]*vo.TagNormalizeItem{{{Kind: enum.TagKindGenre, Values: []string{"悬疑", "悬疑"}}}}
	if !reflect.DeepEqual(normalizer.requests, want) {
		t.Fatalf("空值与越界槽位不应发起归一，有效项一次归一: got %+v, want %+v", normalizer.requests, want)
	}
}
