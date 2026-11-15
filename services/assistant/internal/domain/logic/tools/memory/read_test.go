package memory

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// recallFakeRepo 偏好仓储替身，记录读取次数与条数上限
type recallFakeRepo struct {
	facts    []*entity.UserPreference
	err      error
	calls    int
	gotLimit int
}

var _ adapter.UserPreferenceRepository = (*recallFakeRepo)(nil)

func (f *recallFakeRepo) ListUserPreferenceByUser(_ context.Context, _ int64, limit int) ([]*entity.UserPreference, error) {
	f.calls++
	f.gotLimit = limit
	if f.err != nil {
		return nil, f.err
	}
	if limit > 0 && len(f.facts) > limit {
		return f.facts[:limit], nil
	}
	return f.facts, nil
}

func (f *recallFakeRepo) UpsertUserPreference(context.Context, *entity.UserPreference) error {
	return nil
}

func (f *recallFakeRepo) DeleteUserPreference(context.Context, int64, enum.Slot, string) (int64, error) {
	return 0, nil
}

func (f *recallFakeRepo) DeleteUserPreferenceById(context.Context, int64, string) (int64, error) {
	return 0, nil
}

// recallTestFact 构造一条偏好
func recallTestFact(slot enum.Slot, value string) *entity.UserPreference {
	return &entity.UserPreference{Slot: slot, Value: value}
}

// recallTestTagText 把标签渲染为「kind:value/polarity/source」，便于整体比较
func recallTestTagText(tags []vo.TagCondition) []string {
	texts := make([]string, 0, len(tags))
	for _, tag := range tags {
		texts = append(texts, string(tag.Kind)+":"+tag.Value+"/"+string(tag.Polarity)+"/"+string(tag.Source))
	}
	return texts
}

// TestRecall_TruncatesAndMerges 验证只读 10 条、固定行序、同维度顿号合并且不输出会话槽位
func TestRecall_TruncatesAndMerges(t *testing.T) {
	repo := &recallFakeRepo{facts: []*entity.UserPreference{
		recallTestFact(enum.SlotGenrePrefer, "悬疑"),
		recallTestFact(enum.SlotCity, "上海"),
		recallTestFact(enum.SlotGenreAvoid, "恐怖"),
		recallTestFact(enum.SlotBudgetMax, "300"),
		recallTestFact(enum.SlotVenuePrefer, "上海大剧院"),
		recallTestFact(enum.SlotTimePref, "周末"),
		recallTestFact(enum.SlotVenueAvoid, "小剧场"),
		recallTestFact(enum.SlotArtistPrefer, "周深"),
		recallTestFact(enum.SlotArtistAvoid, "某某"),
		recallTestFact(enum.SlotGenrePrefer, "话剧"),
		recallTestFact(enum.SlotVenuePrefer, "保利剧院"),
		recallTestFact(enum.SlotArtistPrefer, "五月天"),
	}}
	manager := NewManager(repo, nil, nil)

	block := manager.Recall(context.Background(), 1001)

	if repo.calls != 1 || repo.gotLimit != preferenceRecallLimit {
		t.Fatalf("应按上限读取一次: calls=%d limit=%d", repo.calls, repo.gotLimit)
	}
	want := strings.Join([]string{
		preferenceRecallHeader,
		"类型偏好：悬疑、话剧",
		"排除类型：恐怖",
		"场馆偏好：上海大剧院",
		"排除场馆：小剧场",
		"艺人偏好：周深",
		"排除艺人：某某",
	}, "\n")
	if block != want {
		t.Fatalf("注入块不符:\ngot:\n%s\nwant:\n%s", block, want)
	}
	if !strings.HasPrefix(block, preferenceRecallHeader) {
		t.Fatalf("首行必须是固定文案: %s", block)
	}
	if strings.Contains(block, "保利剧院") || strings.Contains(block, "五月天") {
		t.Fatalf("超出上限的偏好不应注入: %s", block)
	}
}

// TestRecall_ReadError 验证读取失败返回空块
func TestRecall_ReadError(t *testing.T) {
	repo := &recallFakeRepo{err: errors.New("db down")}
	manager := NewManager(repo, nil, nil)

	if block := manager.Recall(context.Background(), 1001); block != "" {
		t.Fatalf("读取失败应返回空块，实际 %q", block)
	}
}

// TestRecall_Empty 验证无偏好时返回空块
func TestRecall_Empty(t *testing.T) {
	repo := &recallFakeRepo{facts: []*entity.UserPreference{}}
	manager := NewManager(repo, nil, nil)

	if block := manager.Recall(context.Background(), 1001); block != "" {
		t.Fatalf("空列表应返回空块，实际 %q", block)
	}
}

// TestTags_ReadError 验证读取失败返回 nil
func TestTags_ReadError(t *testing.T) {
	repo := &recallFakeRepo{err: errors.New("db down")}
	manager := NewManager(repo, nil, nil)

	if tags := manager.Tags(context.Background(), 1001); tags != nil {
		t.Fatalf("读取失败应返回 nil，实际 %+v", tags)
	}
}

// TestTags_ProjectsSixSlots 验证成功读取后按六个记忆槽位投影
func TestTags_ProjectsSixSlots(t *testing.T) {
	repo := &recallFakeRepo{facts: []*entity.UserPreference{
		recallTestFact(enum.SlotGenrePrefer, "悬疑"),
		recallTestFact(enum.SlotGenreAvoid, "恐怖"),
		recallTestFact(enum.SlotVenuePrefer, "上海大剧院"),
		recallTestFact(enum.SlotVenueAvoid, "小剧场"),
		recallTestFact(enum.SlotArtistPrefer, "周深"),
		recallTestFact(enum.SlotArtistAvoid, "某某"),
	}}
	manager := NewManager(repo, nil, nil)

	tags := manager.Tags(context.Background(), 1001)

	if repo.calls != 1 || repo.gotLimit != preferenceRecallLimit {
		t.Fatalf("应按上限读取一次: calls=%d limit=%d", repo.calls, repo.gotLimit)
	}
	want := []string{
		"genre:悬疑/include/memory",
		"genre:恐怖/exclude/memory",
		"venue:上海大剧院/include/memory",
		"venue:小剧场/exclude/memory",
		"artist:周深/include/memory",
		"artist:某某/exclude/memory",
	}
	got := recallTestTagText(tags)
	if len(got) != len(want) {
		t.Fatalf("投影条数不符: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个投影标签不符: got %v, want %v", i, got, want)
		}
	}
}

// projectTestTagText 把标签渲染为「kind:value/polarity/source」，便于整体比较
func projectTestTagText(tags []vo.TagCondition) []string {
	texts := make([]string, 0, len(tags))
	for _, tag := range tags {
		texts = append(texts, string(tag.Kind)+":"+tag.Value+"/"+string(tag.Polarity)+"/"+string(tag.Source))
	}
	return texts
}

// TestProject_MapsSixSlots 逐键断言六个记忆槽位的维度、极性与来源
func TestProject_MapsSixSlots(t *testing.T) {
	cases := []struct {
		name string
		slot enum.Slot
		want string
	}{
		{"偏好类型", enum.SlotGenrePrefer, "genre:值/include/memory"},
		{"排除类型", enum.SlotGenreAvoid, "genre:值/exclude/memory"},
		{"偏好场馆", enum.SlotVenuePrefer, "venue:值/include/memory"},
		{"排除场馆", enum.SlotVenueAvoid, "venue:值/exclude/memory"},
		{"偏好艺人", enum.SlotArtistPrefer, "artist:值/include/memory"},
		{"排除艺人", enum.SlotArtistAvoid, "artist:值/exclude/memory"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tags := UserPreferences([]*entity.UserPreference{{Slot: c.slot, Value: "值"}}).Project()
			got := projectTestTagText(tags)
			if len(got) != 1 || got[0] != c.want {
				t.Fatalf("投影不符: got %v, want [%s]", got, c.want)
			}
		})
	}
}

// TestProject_SkipsSessionSlots 验证城市、时间窗与预算不产生标签
func TestProject_SkipsSessionSlots(t *testing.T) {
	facts := []*entity.UserPreference{
		{Slot: enum.SlotCity, Value: "上海"},
		{Slot: enum.SlotBudgetMax, Value: "300"},
		{Slot: enum.SlotTimePref, Value: "周末"},
	}
	if tags := UserPreferences(facts).Project(); len(tags) != 0 {
		t.Fatalf("会话槽位不应产生标签: %+v", tags)
	}
}

// TestProject_SkipsBlankValue 验证空取值被跳过
func TestProject_SkipsBlankValue(t *testing.T) {
	facts := []*entity.UserPreference{
		{Slot: enum.SlotGenrePrefer, Value: "  "},
		{Slot: enum.SlotVenuePrefer, Value: ""},
	}
	if tags := UserPreferences(facts).Project(); len(tags) != 0 {
		t.Fatalf("空取值不应产生标签: %+v", tags)
	}
}

// TestProject_KeepsInputOrder 验证保持入参顺序且来源固定为记忆
func TestProject_KeepsInputOrder(t *testing.T) {
	facts := []*entity.UserPreference{
		{Slot: enum.SlotArtistPrefer, Value: "周深"},
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
		{Slot: enum.SlotGenreAvoid, Value: "恐怖"},
	}
	want := []string{
		"artist:周深/include/memory",
		"genre:悬疑/include/memory",
		"genre:恐怖/exclude/memory",
	}
	got := projectTestTagText(UserPreferences(facts).Project())
	if len(got) != len(want) {
		t.Fatalf("投影条数不符: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个投影标签不符: got %v, want %v", i, got, want)
		}
	}
}

// TestRecallBlock_PrefersSourceValue 验证有原话展示原话，原话为空或无原话回退规范值
func TestRecallBlock_PrefersSourceValue(t *testing.T) {
	source := "悬疑剧"
	empty := ""
	cases := []struct {
		name  string
		facts []*entity.UserPreference
		want  string
	}{
		{
			name:  "有原话展示原话",
			facts: []*entity.UserPreference{{Slot: enum.SlotGenrePrefer, Value: "悬疑", SourceValue: &source}},
			want:  preferenceRecallHeader + "\n类型偏好：悬疑剧",
		},
		{
			name:  "原话为空回退规范值",
			facts: []*entity.UserPreference{{Slot: enum.SlotGenrePrefer, Value: "悬疑", SourceValue: &empty}},
			want:  preferenceRecallHeader + "\n类型偏好：悬疑",
		},
		{
			name:  "无原话回退规范值",
			facts: []*entity.UserPreference{{Slot: enum.SlotGenrePrefer, Value: "悬疑"}},
			want:  preferenceRecallHeader + "\n类型偏好：悬疑",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := UserPreferences(c.facts).RecallBlock(); got != c.want {
				t.Fatalf("注入块不符:\ngot:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
}

// TestProject_UsesCanonicalValue 验证检索投影始终使用规范值而非用户原话
func TestProject_UsesCanonicalValue(t *testing.T) {
	source := "悬疑剧"
	facts := []*entity.UserPreference{{Slot: enum.SlotGenrePrefer, Value: "悬疑", SourceValue: &source}}
	got := projectTestTagText(UserPreferences(facts).Project())
	want := []string{"genre:悬疑/include/memory"}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("投影应使用规范值: got %v, want %v", got, want)
	}
}
