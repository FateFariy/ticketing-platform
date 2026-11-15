package memory

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// TestSanitizeDrafts 断言越界槽位、非法极性、空值与同槽同值去重
func TestSanitizeDrafts(t *testing.T) {
	cases := []struct {
		name   string
		drafts []*PreferenceDraft
		want   PreferenceDrafts
	}{
		{
			name: "空白取值丢弃",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "   ", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenrePrefer, "", enum.PreferencePolarityPrefer),
			},
			want: nil,
		},
		{
			name: "越界槽位丢弃",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotCity, "上海", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotBudgetMax, "300", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotTimePref, "周末", enum.PreferencePolarityPrefer),
			},
			want: nil,
		},
		{
			name: "非法极性丢弃",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarity(enum.TagPolarityInclude)),
			},
			want: nil,
		},
		{
			name: "同槽位同值保留最后一次",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenreAvoid, "悬疑", enum.PreferencePolarityAvoid),
				testDraft(enum.SlotGenrePrefer, " 悬疑 ", enum.PreferencePolarityAvoid),
			},
			want: []*PreferenceDraft{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
		},
		{
			name: "取值去除首尾空白",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "  话剧 ", enum.PreferencePolarityPrefer),
			},
			want: []*PreferenceDraft{
				{Slot: enum.SlotGenrePrefer, Value: "话剧", Polarity: enum.PreferencePolarityPrefer},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := PreferenceDrafts(c.drafts).Sanitize()
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Sanitize 结果不符:\n got  %+v\n want %+v", got, c.want)
			}
		})
	}
}

// normalizeRequest 单次批量归一调用的入参
type normalizeRequest struct {
	kind   enum.TagKind // 标签维度
	values []string     // 请求取值
}

// normalizerFake 记录归一入参，并按取值模拟候选与失败
type normalizerFake struct {
	calls      int                 // 批量归一调用次数
	requests   []normalizeRequest  // 每次批量归一入参
	candidates map[string][]string // 取值 → 候选
	failing    map[string]bool     // 取值 → 归一失败
}

var _ adapter.TagNormalizer = (*normalizerFake)(nil)

// NormalizeTags 按取值逐项回填预设候选；任一取值命中失败则整批返回错误
func (f *normalizerFake) NormalizeTags(_ context.Context, kind enum.TagKind, values []string) ([][]string, error) {
	f.calls++
	f.requests = append(f.requests, normalizeRequest{kind: kind, values: append([]string(nil), values...)})
	candidates := make([][]string, len(values))
	for i, value := range values {
		if f.failing[value] {
			return nil, errors.New("program unavailable")
		}
		candidates[i] = f.candidates[value]
	}
	return candidates, nil
}

// normalizeTestManager 构造只带归一端口的记忆管理器
func normalizeTestManager(normalizer adapter.TagNormalizer) *Manager {
	return NewManager(&memoryFakeRepo{}, normalizer, nil)
}

// TestNormalizeDrafts_BatchByKind 断言同维度一次批量归一，并覆盖有候选、正向零候选与负向保留原值
func TestNormalizeDrafts_BatchByKind(t *testing.T) {
	normalizer := &normalizerFake{candidates: map[string][]string{
		"恐怖片":   {"恐怖", "恐怖片"},
		"上海大剧院": {"上海大剧院"},
	}}
	drafts := PreferenceDrafts{
		testDraft(enum.SlotGenrePrefer, "恐怖片", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotGenreAvoid, "相声", enum.PreferencePolarityAvoid),
		testDraft(enum.SlotVenuePrefer, "上海大剧院", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotArtistAvoid, "五月天", enum.PreferencePolarityAvoid),
	}
	got := normalizeTestManager(normalizer).normalizeDrafts(context.Background(), drafts)
	want := map[string]tagNormalizeOutcome{
		testDraft(enum.SlotGenrePrefer, "恐怖片", enum.PreferencePolarityPrefer).Key():   {value: "恐怖", write: true},
		testDraft(enum.SlotGenreAvoid, "相声", enum.PreferencePolarityAvoid).Key():      {value: "相声", write: true},
		testDraft(enum.SlotVenuePrefer, "上海大剧院", enum.PreferencePolarityPrefer).Key(): {value: "上海大剧院", write: true},
		testDraft(enum.SlotArtistAvoid, "五月天", enum.PreferencePolarityAvoid).Key():    {value: "五月天", write: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("归一结果不符:\n got  %+v\n want %+v", got, want)
	}
	wantRequests := []normalizeRequest{
		{kind: enum.TagKindGenre, values: []string{"恐怖片", "相声"}},
		{kind: enum.TagKindVenue, values: []string{"上海大剧院"}},
		{kind: enum.TagKindArtist, values: []string{"五月天"}},
	}
	if !reflect.DeepEqual(normalizer.requests, wantRequests) {
		t.Fatalf("应按维度批量归一:\n got  %+v\n want %+v", normalizer.requests, wantRequests)
	}
}

// TestNormalizeDrafts_KindErrorFailsGroup 断言某维度报错时同维度全部标记失败且不影响其他维度
func TestNormalizeDrafts_KindErrorFailsGroup(t *testing.T) {
	normalizer := &normalizerFake{
		candidates: map[string][]string{"上海大剧院": {"上海大剧院"}},
		failing:    map[string]bool{"悬疑": true},
	}
	drafts := PreferenceDrafts{
		testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotGenreAvoid, "恐怖", enum.PreferencePolarityAvoid),
		testDraft(enum.SlotVenuePrefer, "上海大剧院", enum.PreferencePolarityPrefer),
	}
	got := normalizeTestManager(normalizer).normalizeDrafts(context.Background(), drafts)
	want := map[string]tagNormalizeOutcome{
		testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer).Key():    {failed: true},
		testDraft(enum.SlotGenreAvoid, "恐怖", enum.PreferencePolarityAvoid).Key():      {failed: true},
		testDraft(enum.SlotVenuePrefer, "上海大剧院", enum.PreferencePolarityPrefer).Key(): {value: "上海大剧院", write: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("归一结果不符:\n got  %+v\n want %+v", got, want)
	}
}

// TestNormalizeDrafts_NilNormalizer 断言缺少归一端口时保留原值写入且不发起归一
func TestNormalizeDrafts_NilNormalizer(t *testing.T) {
	drafts := PreferenceDrafts{
		testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotArtistAvoid, "五月天", enum.PreferencePolarityAvoid),
	}
	got := normalizeTestManager(nil).normalizeDrafts(context.Background(), drafts)
	want := map[string]tagNormalizeOutcome{
		testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer).Key(): {value: "悬疑", write: true},
		testDraft(enum.SlotArtistAvoid, "五月天", enum.PreferencePolarityAvoid).Key(): {value: "五月天", write: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("缺少归一端口应保留原值: %+v", got)
	}
}

// TestBuildResolvePlan 表驱动覆盖四条消解规则
func TestBuildResolvePlan(t *testing.T) {
	cases := []struct {
		name        string
		drafts      []*PreferenceDraft
		wantUpserts []resolveWrite
		wantDeletes []resolveDelete
	}{
		{
			name: "同值同极性只写一次",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenrePrefer, " 悬疑 ", enum.PreferencePolarityPrefer),
			},
			wantUpserts: []resolveWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
			},
			wantDeletes: []resolveDelete{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑"},
			},
		},
		{
			name: "同值反极性覆盖并删对立槽位",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenreAvoid, "悬疑", enum.PreferencePolarityAvoid),
			},
			wantUpserts: []resolveWrite{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
			wantDeletes: []resolveDelete{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
			},
		},
		{
			name: "同槽位新值只新增且不删除同槽既有值",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer),
			},
			wantUpserts: []resolveWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
				{Slot: enum.SlotGenrePrefer, Value: "话剧", Polarity: enum.PreferencePolarityPrefer},
			},
			wantDeletes: []resolveDelete{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑"},
				{Slot: enum.SlotGenreAvoid, Value: "话剧"},
			},
		},
		{
			name: "先正向后负向同值只保留最后一条",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenreAvoid, "悬疑", enum.PreferencePolarityAvoid),
			},
			wantUpserts: []resolveWrite{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
			wantDeletes: []resolveDelete{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
			},
		},
		{
			name: "先负向后正向同值只保留最后一条",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotVenueAvoid, "上海大剧院", enum.PreferencePolarityAvoid),
				testDraft(enum.SlotVenuePrefer, "上海大剧院", enum.PreferencePolarityPrefer),
			},
			wantUpserts: []resolveWrite{
				{Slot: enum.SlotVenuePrefer, Value: "上海大剧院", Polarity: enum.PreferencePolarityPrefer},
			},
			wantDeletes: []resolveDelete{
				{Slot: enum.SlotVenueAvoid, Value: "上海大剧院"},
			},
		},
		{
			name: "越界槽位空取值与非法极性不产出计划",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotCity, "上海", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenrePrefer, "  ", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarity(enum.TagPolarityInclude)),
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan := PreferenceDrafts(c.drafts).resolvePlan()
			if !reflect.DeepEqual(plan.upserts, c.wantUpserts) {
				t.Fatalf("写入计划不符:\n got  %+v\n want %+v", plan.upserts, c.wantUpserts)
			}
			if !reflect.DeepEqual(plan.deletes, c.wantDeletes) {
				t.Fatalf("删除计划不符:\n got  %+v\n want %+v", plan.deletes, c.wantDeletes)
			}
		})
	}
}

// TestResolve_ExecutePlan 断言写入字段完整并清理对立槽位
func TestResolve_ExecutePlan(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid-1" })
	drafts := []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer),
	}
	failures := manager.resolve(context.Background(), 1001, drafts)
	if len(failures) != 0 {
		t.Fatalf("消解不应产生失败: %+v", failures)
	}
	if len(repo.upserts) != 1 {
		t.Fatalf("应写入一条偏好: %+v", repo.upserts)
	}
	fact := repo.upserts[0]
	if fact.PreferenceId != "pid-1" || fact.UserId != 1001 {
		t.Fatalf("偏好 ID 或用户不符: %+v", fact)
	}
	if fact.Schema != string(enum.PreferenceSchemaGenre) || fact.Slot != enum.SlotGenrePrefer ||
		fact.Value != "话剧" || fact.Polarity != enum.PreferencePolarityPrefer || fact.Content != "" {
		t.Fatalf("偏好字段不符: %+v", fact)
	}
	wantDeletes := []memoryDeleted{{slot: enum.SlotGenreAvoid, value: "话剧"}}
	if !reflect.DeepEqual(repo.deletes, wantDeletes) {
		t.Fatalf("删除入参不符: got %+v, want %+v", repo.deletes, wantDeletes)
	}
}

// TestResolve_WriteErrorKeepsGoing 断言写入失败仍继续执行删除并返回逐项错误
func TestResolve_WriteErrorKeepsGoing(t *testing.T) {
	repo := &memoryFakeRepo{upsertErr: errors.New("db down")}
	manager := NewManager(repo, nil, func() string { return "pid" })
	failures := manager.resolve(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer),
	})
	if failures[testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer).Key()] == nil {
		t.Fatal("写入失败应返回逐项错误")
	}
	if len(repo.deletes) != 1 {
		t.Fatalf("写入失败不应阻断删除: %+v", repo.deletes)
	}
}

// TestWrite_NormalizesAndPersists 断言规范值与原话分别落库、回填规范值并清理对立槽位
func TestWrite_NormalizesAndPersists(t *testing.T) {
	repo := &memoryFakeRepo{}
	normalizer := &normalizerFake{candidates: map[string][]string{"恐怖片": {"恐怖"}}}
	manager := NewManager(repo, normalizer, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, " 恐怖片 ", enum.PreferencePolarityPrefer)})
	if len(results) != 1 || !results[0].Written {
		t.Fatalf("有候选应写入: %+v", results)
	}
	if results[0].Value != "恐怖" || results[0].Reason != "" {
		t.Fatalf("逐项结果应回填规范值: %+v", results[0])
	}
	if normalizer.calls != 1 {
		t.Fatalf("应只归一一次，实际 %d 次", normalizer.calls)
	}
	if len(repo.upserts) != 1 {
		t.Fatalf("应写入一条偏好: %+v", repo.upserts)
	}
	fact := repo.upserts[0]
	if fact.PreferenceId != "pid" || fact.UserId != 1001 || fact.Slot != enum.SlotGenrePrefer ||
		fact.Value != "恐怖" || fact.Polarity != enum.PreferencePolarityPrefer {
		t.Fatalf("偏好字段不符: %+v", fact)
	}
	if fact.SourceValue == nil || *fact.SourceValue != "恐怖片" {
		t.Fatalf("应按去空白后的用户原话落库: %+v", fact)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenreAvoid, value: "恐怖"}) {
		t.Fatalf("极性覆盖应删除对立槽位同值: %+v", repo.deletes)
	}
}

// TestWrite_NoCandidateSkipsPersist 断言正向无候选标记未匹配且不写库
func TestWrite_NoCandidateSkipsPersist(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, &normalizerFake{}, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer)})
	if len(results) != 1 || results[0].Written {
		t.Fatalf("无候选不应写入: %+v", results)
	}
	if results[0].Reason != PreferenceWriteReasonNotMatched {
		t.Fatalf("无候选应标记 not_matched: %+v", results[0])
	}
	if len(repo.upserts) != 0 || len(repo.deletes) != 0 {
		t.Fatalf("无候选不得触碰仓储: upserts=%+v deletes=%+v", repo.upserts, repo.deletes)
	}
}

// TestWrite_AvoidKeepsOriginal 断言负向无候选按请求原值写入并返回成功
func TestWrite_AvoidKeepsOriginal(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, &normalizerFake{}, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenreAvoid, "恐怖", enum.PreferencePolarityAvoid)})
	if len(results) != 1 || !results[0].Written {
		t.Fatalf("负向无候选应写入原值: %+v", results)
	}
	if results[0].Value != "恐怖" || results[0].Reason != "" {
		t.Fatalf("逐项结果应保留原值: %+v", results[0])
	}
	if len(repo.upserts) != 1 || repo.upserts[0].Value != "恐怖" {
		t.Fatalf("应按原值落库: %+v", repo.upserts)
	}
	if repo.upserts[0].SourceValue == nil || *repo.upserts[0].SourceValue != "恐怖" {
		t.Fatalf("零候选保留原值时原话也应落库: %+v", repo.upserts[0])
	}
}

// TestWrite_NormalizeFailure 断言归一不可用标记写入失败且不写库
func TestWrite_NormalizeFailure(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, &normalizerFake{failing: map[string]bool{"悬疑": true}}, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer)})
	if len(results) != 1 || results[0].Written {
		t.Fatalf("归一失败不应写入: %+v", results)
	}
	if results[0].Reason != PreferenceWriteReasonWriteFailed {
		t.Fatalf("归一失败应标记 write_failed: %+v", results[0])
	}
	if len(repo.upserts) != 0 || len(repo.deletes) != 0 {
		t.Fatalf("归一失败不得触碰仓储: upserts=%+v deletes=%+v", repo.upserts, repo.deletes)
	}
}

// TestWrite_InvalidDraftSkipsPersist 断言越界槽位、空取值与非法极性按项标记失败且不写库
func TestWrite_InvalidDraftSkipsPersist(t *testing.T) {
	cases := []struct {
		name       string
		draft      *PreferenceDraft
		wantReason string
	}{
		{name: "城市槽位", draft: testDraft(enum.SlotCity, "上海", enum.PreferencePolarityPrefer), wantReason: PreferenceWriteReasonInvalidSlot},
		{name: "空取值", draft: testDraft(enum.SlotGenrePrefer, "  ", enum.PreferencePolarityPrefer), wantReason: PreferenceWriteReasonNotMatched},
		{name: "非法极性", draft: testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarity(enum.TagPolarityInclude)), wantReason: PreferenceWriteReasonNotMatched},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &memoryFakeRepo{}
			normalizer := &normalizerFake{}
			manager := NewManager(repo, normalizer, func() string { return "pid" })

			results := manager.Write(context.Background(), 1001, []*PreferenceDraft{c.draft})
			if len(results) != 1 || results[0].Written {
				t.Fatalf("非法草案不应写入: %+v", results)
			}
			if results[0].Reason != c.wantReason {
				t.Fatalf("失败原因不符: got %q, want %q", results[0].Reason, c.wantReason)
			}
			if normalizer.calls != 0 {
				t.Fatalf("非法草案不应归一: %d", normalizer.calls)
			}
			if len(repo.upserts) != 0 || len(repo.deletes) != 0 {
				t.Fatalf("非法草案不得触碰仓储: upserts=%+v deletes=%+v", repo.upserts, repo.deletes)
			}
		})
	}
}

// TestWrite_BatchPerItemResults 断言批量写入返回与入参等长的逐项结果，非法、标准化与负向保留互不影响
func TestWrite_BatchPerItemResults(t *testing.T) {
	repo := &memoryFakeRepo{}
	normalizer := &normalizerFake{candidates: map[string][]string{
		"悬疑": {"悬疑剧"},
		"话剧": {"话剧"},
	}}
	manager := NewManager(repo, normalizer, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotGenreAvoid, "恐怖", enum.PreferencePolarityAvoid),
		testDraft(enum.SlotCity, "上海", enum.PreferencePolarityPrefer),
	})
	if len(results) != 4 {
		t.Fatalf("逐项结果条数应与入参一致: %d", len(results))
	}
	wantValues := []string{"悬疑剧", "话剧", "恐怖", "上海"}
	wantReasons := []string{"", "", "", PreferenceWriteReasonInvalidSlot}
	for i := range wantReasons {
		if results[i].Reason != wantReasons[i] {
			t.Fatalf("第 %d 项失败原因不符: %+v", i, results[i])
		}
		if results[i].Value != wantValues[i] {
			t.Fatalf("第 %d 项回填值不符: %+v", i, results[i])
		}
	}
	if normalizer.calls != 1 || len(normalizer.requests) != 1 || len(normalizer.requests[0].values) != 3 {
		t.Fatalf("三条同维度取值应一次批量归一，实际 calls=%d requests=%+v", normalizer.calls, normalizer.requests)
	}
	if len(repo.upserts) != 3 {
		t.Fatalf("应写入三条偏好: %+v", repo.upserts)
	}
}

// TestWrite_PartialWriteFailure 断言单条落库失败只标记该项且不回滚同批其余项
func TestWrite_PartialWriteFailure(t *testing.T) {
	repo := &memoryFakeRepo{upsertFailOn: map[string]bool{"话剧": true}}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
		testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer),
	})
	if len(results) != 2 {
		t.Fatalf("逐项结果条数不符: %d", len(results))
	}
	if !results[0].Written || results[0].Reason != "" {
		t.Fatalf("成功项应按写入成功返回: %+v", results[0])
	}
	if results[1].Written || results[1].Reason != PreferenceWriteReasonWriteFailed {
		t.Fatalf("落库失败项应标记 write_failed: %+v", results[1])
	}
	if len(repo.upserts) != 1 || repo.upserts[0].Value != "悬疑" {
		t.Fatalf("失败项不得回滚已写入项: %+v", repo.upserts)
	}
}

// TestWrite_PolarityReversal 断言同值反极性写入时覆盖并删除对立条目
func TestWrite_PolarityReversal(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenreAvoid, "悬疑", enum.PreferencePolarityAvoid)})
	if len(results) != 1 || !results[0].Written {
		t.Fatalf("反极性写入应成功: %+v", results)
	}
	if len(repo.upserts) != 1 || repo.upserts[0].Slot != enum.SlotGenreAvoid {
		t.Fatalf("应写入负向槽位: %+v", repo.upserts)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑"}) {
		t.Fatalf("应删除对立正向条目: %+v", repo.deletes)
	}
}

// TestWrite_OppositePolarityInOneBatch 断言同批同一规范值的相反极性只落最后一条，不产生互相删除
func TestWrite_OppositePolarityInOneBatch(t *testing.T) {
	cases := []struct {
		name       string
		drafts     []*PreferenceDraft
		wantSlot   enum.Slot
		wantDelete memoryDeleted
	}{
		{
			name: "先正向后负向",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
				testDraft(enum.SlotGenreAvoid, "悬疑", enum.PreferencePolarityAvoid),
			},
			wantSlot:   enum.SlotGenreAvoid,
			wantDelete: memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑"},
		},
		{
			name: "先负向后正向",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenreAvoid, "悬疑", enum.PreferencePolarityAvoid),
				testDraft(enum.SlotGenrePrefer, "悬疑", enum.PreferencePolarityPrefer),
			},
			wantSlot:   enum.SlotGenrePrefer,
			wantDelete: memoryDeleted{slot: enum.SlotGenreAvoid, value: "悬疑"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &memoryFakeRepo{}
			manager := NewManager(repo, nil, func() string { return "pid" })

			manager.Write(context.Background(), 1001, c.drafts)
			if len(repo.upserts) != 1 || repo.upserts[0].Slot != c.wantSlot {
				t.Fatalf("同批相反极性应只落最后一条: %+v", repo.upserts)
			}
			if len(repo.deletes) != 1 || repo.deletes[0] != c.wantDelete {
				t.Fatalf("不应产生互相删除: %+v", repo.deletes)
			}
		})
	}
}

// TestWrite_RepoError 断言仓储写入失败按项标记 write_failed
func TestWrite_RepoError(t *testing.T) {
	repo := &memoryFakeRepo{upsertErr: errors.New("db down")}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer)})
	if len(results) != 1 || results[0].Written || results[0].Reason != PreferenceWriteReasonWriteFailed {
		t.Fatalf("仓储失败应标记 write_failed: %+v", results)
	}
}

// TestWrite_EmptyUserSkips 断言缺少用户身份时全部标记失败且不写库
func TestWrite_EmptyUserSkips(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results := manager.Write(context.Background(), 0,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "话剧", enum.PreferencePolarityPrefer)})
	if len(results) != 1 || results[0].Written || results[0].Reason != PreferenceWriteReasonWriteFailed {
		t.Fatalf("缺少用户身份应标记失败: %+v", results)
	}
	if len(repo.upserts) != 0 {
		t.Fatalf("缺少用户身份不得写库: %+v", repo.upserts)
	}
}

// preference 构造存量偏好
func preference(id string, slot enum.Slot, value string) *entity.UserPreference {
	return &entity.UserPreference{PreferenceId: id, UserId: 1001, Slot: slot, Value: value}
}

// preferenceWithSource 构造带用户原话的存量偏好
func preferenceWithSource(id string, slot enum.Slot, value, source string) *entity.UserPreference {
	return &entity.UserPreference{PreferenceId: id, UserId: 1001, Slot: slot, Value: value, SourceValue: &source}
}

// TestForget_ExactMatch 断言同槽位精确命中直接删除
func TestForget_ExactMatch(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preference("p-1", enum.SlotGenrePrefer, "悬疑")},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: " 悬疑 "},
	})
	if len(results) != 1 || results[0].Deleted != 1 || results[0].Reason != "" {
		t.Fatalf("应删除 1 条: %+v", results)
	}
	if results[0].MatchedValue != "" || results[0].Ambiguous {
		t.Fatalf("精确命中不应回填匹配值或多命中: %+v", results[0])
	}
	want := []memoryDeleted{{slot: enum.SlotGenrePrefer, value: "悬疑"}}
	if len(repo.deletes) != 1 || repo.deletes[0] != want[0] {
		t.Fatalf("精确命中应按请求值删除: %+v", repo.deletes)
	}
}

// TestForget_UniqueContainsMatch 断言无精确命中时按槽族内唯一包含项删除并回填实际删除值
func TestForget_UniqueContainsMatch(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preference("p-1", enum.SlotGenrePrefer, "悬疑剧")},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if len(results) != 1 || results[0].Deleted != 1 {
		t.Fatalf("应删除 1 条: %+v", results)
	}
	if results[0].MatchedValue != "悬疑剧" {
		t.Fatalf("唯一包含命中应回填库中取值: %+v", results[0])
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑剧"}) {
		t.Fatalf("唯一包含命中应按库中值删除: %+v", repo.deletes)
	}
}

// TestForget_MultiContainsMatch 断言槽族内多命中不删除并标记 ambiguous
func TestForget_MultiContainsMatch(t *testing.T) {
	repo := &memoryFakeRepo{
		data: []*entity.UserPreference{
			preference("p-1", enum.SlotGenrePrefer, "悬疑剧"),
			preference("p-2", enum.SlotGenreAvoid, "悬疑电影"),
		},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if len(results) != 1 || results[0].Deleted != 0 || !results[0].Ambiguous || results[0].Reason != "" {
		t.Fatalf("多命中应返回 0 并标记 ambiguous: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("多命中不得执行删除: %+v", repo.deletes)
	}
}

// TestForget_NoMatch 断言无命中时删除 0 行按成功处理且不触达删除
func TestForget_NoMatch(t *testing.T) {
	repo := &memoryFakeRepo{data: []*entity.UserPreference{preference("p-1", enum.SlotGenrePrefer, "话剧")}}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if len(results) != 1 || results[0].Deleted != 0 || results[0].Reason != "" {
		t.Fatalf("无命中应按成功处理: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("无命中不得执行删除: %+v", repo.deletes)
	}
}

// TestForget_EmptyValueClearsSlot 断言空取值直接清空整槽且不读取存量
func TestForget_EmptyValueClearsSlot(t *testing.T) {
	repo := &memoryFakeRepo{listErr: errors.New("不应读取"), deleteRows: 3}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotArtistAvoid, Value: "  "},
	})
	if len(results) != 1 || results[0].Deleted != 3 || results[0].Reason != "" {
		t.Fatalf("应返回删除条数: %+v", results)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotArtistAvoid, value: ""}) {
		t.Fatalf("清空整槽应传空取值: %+v", repo.deletes)
	}
}

// TestForget_ListError 断言读取存量失败时逐项标记 delete_failed
func TestForget_ListError(t *testing.T) {
	repo := &memoryFakeRepo{listErr: errors.New("db down")}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if len(results) != 1 || results[0].Reason != PreferenceForgetReasonDeleteFailed {
		t.Fatalf("读取存量失败应标记 delete_failed: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("读取失败不得执行删除: %+v", repo.deletes)
	}
}

// TestForget_BatchItems 断言一次调用只读一次存量，逐项返回删除条数、匹配值与失败原因
func TestForget_BatchItems(t *testing.T) {
	repo := &memoryFakeRepo{
		data: []*entity.UserPreference{
			preference("p-1", enum.SlotGenrePrefer, "悬疑剧"),
			preference("p-2", enum.SlotGenreAvoid, "恐怖"),
			preference("p-3", enum.SlotVenuePrefer, "上海大剧院"),
		},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotVenuePrefer, Value: "上海大剧院"},
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
		{Slot: enum.SlotGenreAvoid, Value: "惊悚"},
		{Slot: enum.SlotArtistAvoid, Value: ""},
		{Slot: enum.SlotCity, Value: "上海"},
	})
	if len(results) != 5 {
		t.Fatalf("逐项结果条数应与入参一致: %d", len(results))
	}
	if results[0].Deleted != 1 || results[0].MatchedValue != "" {
		t.Fatalf("精确命中项结果不符: %+v", results[0])
	}
	if results[1].Deleted != 1 || results[1].MatchedValue != "悬疑剧" {
		t.Fatalf("唯一包含命中项结果不符: %+v", results[1])
	}
	if results[2].Deleted != 0 || results[2].Reason != "" {
		t.Fatalf("未匹配项应按 0 条成功返回: %+v", results[2])
	}
	if results[3].Deleted != 1 || results[3].Reason != "" {
		t.Fatalf("空取值应清空整槽: %+v", results[3])
	}
	if results[4].Deleted != 0 || results[4].Reason != PreferenceForgetReasonInvalidSlot {
		t.Fatalf("非法槽位应标记 invalid_slot: %+v", results[4])
	}
	want := []memoryDeleted{
		{slot: enum.SlotVenuePrefer, value: "上海大剧院"},
		{slot: enum.SlotGenrePrefer, value: "悬疑剧"},
		{slot: enum.SlotArtistAvoid, value: ""},
	}
	if len(repo.deletes) != len(want) {
		t.Fatalf("删除调用条数不符: got %+v, want %+v", repo.deletes, want)
	}
	for i := range want {
		if repo.deletes[i] != want[i] {
			t.Fatalf("第 %d 次删除入参不符: got %+v, want %+v", i, repo.deletes[i], want[i])
		}
	}
}

// TestForget_NormalizesBeforeMatch 断言长说法先归一为库中规范值再精确命中，按规范值删除并回填差异值
func TestForget_NormalizesBeforeMatch(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preference("p-1", enum.SlotGenrePrefer, "悬疑")},
		deleteRows: 1,
	}
	normalizer := &normalizerFake{candidates: map[string][]string{"悬疑剧": {"悬疑"}}}
	manager := NewManager(repo, normalizer, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: " 悬疑剧 "},
	})
	if len(results) != 1 || results[0].Deleted != 1 || results[0].Reason != "" || results[0].Ambiguous {
		t.Fatalf("归一后应精确命中删除: %+v", results)
	}
	if results[0].MatchedValue != "悬疑" {
		t.Fatalf("应回填库中规范值: %+v", results[0])
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑"}) {
		t.Fatalf("应按库中规范值删除: %+v", repo.deletes)
	}
	wantRequests := []normalizeRequest{{kind: enum.TagKindGenre, values: []string{"悬疑剧"}}}
	if !reflect.DeepEqual(normalizer.requests, wantRequests) {
		t.Fatalf("遗忘应按维度批量归一: %+v", normalizer.requests)
	}
}

// TestForget_MatchBackfillsSourceValue 断言命中后优先回填库中用户原话
func TestForget_MatchBackfillsSourceValue(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preferenceWithSource("p-1", enum.SlotGenrePrefer, "悬疑", "悬疑剧")},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if len(results) != 1 || results[0].Deleted != 1 || results[0].MatchedValue != "悬疑剧" {
		t.Fatalf("应按库中原话回填匹配值: %+v", results)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑"}) {
		t.Fatalf("应按库中规范值删除: %+v", repo.deletes)
	}
}

// TestForget_NormalizeFailureKeepsRequest 断言归一不可用时退化为请求原值匹配
func TestForget_NormalizeFailureKeepsRequest(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preference("p-1", enum.SlotGenrePrefer, "悬疑剧")},
		deleteRows: 1,
	}
	normalizer := &normalizerFake{failing: map[string]bool{"悬疑剧": true}}
	manager := NewManager(repo, normalizer, nil)

	results := manager.Forget(context.Background(), 1001, []*PreferenceForgetInput{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑剧"},
	})
	if len(results) != 1 || results[0].Deleted != 1 || results[0].Reason != "" {
		t.Fatalf("归一不可用应按请求原值命中: %+v", results)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑剧"}) {
		t.Fatalf("应按请求原值删除: %+v", repo.deletes)
	}
}
