package memory

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// memoryDeleted 记录一次按槽位删除的入参
type memoryDeleted struct {
	slot  enum.Slot
	value string
}

// memoryFakeRepo 偏好仓储替身：记录批量写入与删除，可注入存量、错误与删除行数
type memoryFakeRepo struct {
	data        []*entity.UserPreference // 存量偏好
	listErr     error                    // 非 nil 时读取失败
	upsertErr   error                    // 非 nil 时整批写入失败
	deleteErr   error                    // 非 nil 时删除失败
	deleteRows  int64                    // 删除受影响行数
	upsertCalls int                      // 批量写入调用次数
	upserts     []*entity.UserPreference // 写入记录
	deletes     []memoryDeleted          // 删除记录
}

var _ adapter.UserPreferenceRepository = (*memoryFakeRepo)(nil)

// ListUserPreferenceByUser 返回预设存量或注入错误
func (f *memoryFakeRepo) ListUserPreferenceByUser(_ context.Context, _ int64, _ int) ([]*entity.UserPreference, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.data, nil
}

// UpsertUserPreferences 整批记录写入或返回注入错误
func (f *memoryFakeRepo) UpsertUserPreferences(_ context.Context, facts []*entity.UserPreference) error {
	if f.upsertErr != nil {
		return f.upsertErr
	}
	f.upsertCalls++
	f.upserts = append(f.upserts, facts...)
	return nil
}

// DeleteUserPreferenceBySlot 记录删除或返回注入错误
func (f *memoryFakeRepo) DeleteUserPreferenceBySlot(_ context.Context, _ int64, slot enum.Slot, value string) (int64, error) {
	f.deletes = append(f.deletes, memoryDeleted{slot: slot, value: value})
	if f.deleteErr != nil {
		return 0, f.deleteErr
	}
	return f.deleteRows, nil
}

// DeleteUserPreference 写入链路不按 ID 删除或清空
func (f *memoryFakeRepo) DeleteUserPreferenceByIds(_ context.Context, _ int64, _ ...string) (int64, error) {
	return 0, nil
}

// testDraft 构造偏好草案
func testDraft(slot enum.Slot, value string) *PreferenceDraft {
	return &PreferenceDraft{Slot: slot, Value: value}
}

// normalizerFake 记录归一入参，并按取值模拟候选与失败
type normalizerFake struct {
	calls      int                      // 归一调用次数
	requests   [][]*vo.TagNormalizeItem // 每次归一的多组入参
	candidates map[string][]string      // 取值 → 候选
	failing    map[string]bool          // 取值 → 归一失败
	err        error                    // 非 nil 时端口整体失败
}

var _ adapter.TagNormalizer = (*normalizerFake)(nil)

// NormalizeTags 按组回填预设候选；某取值失败时只让该组结果带 Err，端口错误直接上抛
func (f *normalizerFake) NormalizeTags(_ context.Context,
	items []*vo.TagNormalizeItem) ([]*vo.TagNormalizeItemResult, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	snapshot := make([]*vo.TagNormalizeItem, 0, len(items))
	for _, item := range items {
		snapshot = append(snapshot, &vo.TagNormalizeItem{
			Kind:   item.Kind,
			Values: append([]string(nil), item.Values...),
		})
	}
	f.requests = append(f.requests, snapshot)
	results := make([]*vo.TagNormalizeItemResult, 0, len(items))
	for _, item := range items {
		result := &vo.TagNormalizeItemResult{Kind: item.Kind}
		for _, value := range item.Values {
			if f.failing[value] {
				result.Err = "program unavailable"
				break
			}
			result.Candidates = append(result.Candidates, f.candidates[value])
		}
		results = append(results, result)
	}
	return results, nil
}

// TestResolve_ExecutePlan 断言一次批量写入字段完整并清理对立槽位
func TestResolve_ExecutePlan(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid-1" })
	writes := []*mergeWrite{
		{Slot: enum.SlotGenrePrefer, Value: "话剧", Polarity: enum.PreferencePolarityPrefer},
	}
	if err := manager.resolve(context.Background(), 1001, writes); err != nil {
		t.Fatalf("消解不应失败: %v", err)
	}
	if len(repo.upserts) != 1 {
		t.Fatalf("应写入一条偏好: %+v", repo.upserts)
	}
	fact := repo.upserts[0]
	if fact.PreferenceId != "pid-1" || fact.UserId != 1001 {
		t.Fatalf("偏好 ID 或用户不符: %+v", fact)
	}
	if fact.Schema != enum.PreferenceSchemaGenre || fact.Slot != enum.SlotGenrePrefer ||
		fact.Value != "话剧" || fact.Polarity != enum.PreferencePolarityPrefer || fact.Content != "" {
		t.Fatalf("偏好字段不符: %+v", fact)
	}
	wantDeletes := []memoryDeleted{{slot: enum.SlotGenreAvoid, value: "话剧"}}
	if !reflect.DeepEqual(repo.deletes, wantDeletes) {
		t.Fatalf("删除入参不符: got %+v, want %+v", repo.deletes, wantDeletes)
	}
}

// TestResolve_WriteErrorSkipsDelete 断言整批写入失败时上抛错误且不删对立槽位
func TestResolve_WriteErrorSkipsDelete(t *testing.T) {
	repo := &memoryFakeRepo{upsertErr: errors.New("db down")}
	manager := NewManager(repo, nil, func() string { return "pid" })
	err := manager.resolve(context.Background(), 1001, []*mergeWrite{
		{Slot: enum.SlotGenrePrefer, Value: "话剧", Polarity: enum.PreferencePolarityPrefer},
	})
	if err == nil {
		t.Fatal("整批写入失败应返回错误")
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("写入失败不应删除对立槽位: %+v", repo.deletes)
	}
}

// TestWrite_NormalizesAndPersists 断言规范值与原话分别落库、回填规范值并清理对立槽位
func TestWrite_NormalizesAndPersists(t *testing.T) {
	repo := &memoryFakeRepo{}
	normalizer := &normalizerFake{candidates: map[string][]string{"恐怖片": {"恐怖"}}}
	manager := NewManager(repo, normalizer, func() string { return "pid" })

	results, _ := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "恐怖片")})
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
	if fact.Content != "恐怖片" {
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

	results, _ := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "悬疑")})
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

	results, _ := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenreAvoid, "恐怖")})
	if len(results) != 1 || !results[0].Written {
		t.Fatalf("负向无候选应写入原值: %+v", results)
	}
	if results[0].Value != "恐怖" || results[0].Reason != "" {
		t.Fatalf("逐项结果应保留原值: %+v", results[0])
	}
	if len(repo.upserts) != 1 || repo.upserts[0].Value != "恐怖" {
		t.Fatalf("应按原值落库: %+v", repo.upserts)
	}
	if repo.upserts[0].Content != "恐怖" {
		t.Fatalf("零候选保留原值时原话也应落库: %+v", repo.upserts[0])
	}
}

// TestWrite_NormalizeFailure 断言归一不可用标记写入失败且不写库
func TestWrite_NormalizeFailure(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, &normalizerFake{failing: map[string]bool{"悬疑": true}}, func() string { return "pid" })

	results, _ := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "悬疑")})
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

// TestWrite_InvalidDraftSkipsPersist 断言越界槽位与空白取值按项标记失败且不写库
func TestWrite_InvalidDraftSkipsPersist(t *testing.T) {
	cases := []struct {
		name       string
		draft      *PreferenceDraft
		wantReason string
		wantCalls  int
	}{
		{name: "城市槽位", draft: testDraft(enum.SlotCity, "上海"), wantReason: PreferenceWriteReasonInvalidSlot},
		{name: "空白取值", draft: testDraft(enum.SlotGenrePrefer, " "), wantReason: PreferenceWriteReasonNotMatched, wantCalls: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &memoryFakeRepo{}
			normalizer := &normalizerFake{}
			manager := NewManager(repo, normalizer, func() string { return "pid" })

			results, _ := manager.Write(context.Background(), 1001, []*PreferenceDraft{c.draft})
			if len(results) != 1 || results[0].Written {
				t.Fatalf("非法草案不应写入: %+v", results)
			}
			if results[0].Reason != c.wantReason {
				t.Fatalf("失败原因不符: got %q, want %q", results[0].Reason, c.wantReason)
			}
			if normalizer.calls != c.wantCalls {
				t.Fatalf("归一调用次数不符: got %d, want %d", normalizer.calls, c.wantCalls)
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

	results, _ := manager.Write(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
		testDraft(enum.SlotGenrePrefer, "话剧"),
		testDraft(enum.SlotGenreAvoid, "恐怖"),
		testDraft(enum.SlotCity, "上海"),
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
	if normalizer.calls != 1 || len(normalizer.requests) != 1 || len(normalizer.requests[0]) != 1 ||
		len(normalizer.requests[0][0].Values) != 3 {
		t.Fatalf("三条同维度取值应一次批量归一，实际 calls=%d requests=%+v", normalizer.calls, normalizer.requests)
	}
	if len(repo.upserts) != 3 {
		t.Fatalf("应写入三条偏好: %+v", repo.upserts)
	}
}

// TestWrite_BatchUpsert 断言整批消解结果一次落库
func TestWrite_BatchUpsert(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results, err := manager.Write(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
		testDraft(enum.SlotVenuePrefer, "上海大剧院"),
	})
	if err != nil {
		t.Fatalf("批量写入不应失败: %v", err)
	}
	if len(results) != 2 || !results[0].Written || !results[1].Written {
		t.Fatalf("两项均应写入成功: %+v", results)
	}
	if repo.upsertCalls != 1 || len(repo.upserts) != 2 {
		t.Fatalf("两项应一次落库: calls=%d upserts=%+v", repo.upsertCalls, repo.upserts)
	}
}

// TestWrite_NormalizerError 断言归一端口失败时返回整调用错误、无逐项结果且不落库
func TestWrite_NormalizerError(t *testing.T) {
	repo := &memoryFakeRepo{}
	portErr := errors.New("program unavailable")
	manager := NewManager(repo, &normalizerFake{err: portErr}, nil)

	results, err := manager.Write(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
	})
	if !errors.Is(err, portErr) {
		t.Fatalf("归一端口失败应返回整调用错误: %v", err)
	}
	if results != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", results)
	}
	if repo.upsertCalls != 0 || len(repo.upserts) != 0 {
		t.Fatalf("归一失败不得落库: calls=%d upserts=%+v", repo.upsertCalls, repo.upserts)
	}
}

// TestWrite_PolarityReversal 断言同值反极性写入时覆盖并删除对立条目
func TestWrite_PolarityReversal(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results, _ := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenreAvoid, "悬疑")})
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
				testDraft(enum.SlotGenrePrefer, "悬疑"),
				testDraft(enum.SlotGenreAvoid, "悬疑"),
			},
			wantSlot:   enum.SlotGenreAvoid,
			wantDelete: memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑"},
		},
		{
			name: "先负向后正向",
			drafts: []*PreferenceDraft{
				testDraft(enum.SlotGenreAvoid, "悬疑"),
				testDraft(enum.SlotGenrePrefer, "悬疑"),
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

// TestWrite_RepoError 断言批量落库失败是整调用失败：返回错误、无逐项结果、不删对立槽位
func TestWrite_RepoError(t *testing.T) {
	repo := &memoryFakeRepo{upsertErr: errors.New("db down")}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results, err := manager.Write(context.Background(), 1001,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "话剧")})
	if err == nil {
		t.Fatal("批量落库失败应返回整调用错误")
	}
	if results != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("批量落库失败不得删除对立槽位: %+v", repo.deletes)
	}
}

// TestWrite_EmptyUserFails 断言缺少用户身份时返回整调用错误、无逐项结果且不写库
func TestWrite_EmptyUserFails(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, func() string { return "pid" })

	results, err := manager.Write(context.Background(), 0,
		[]*PreferenceDraft{testDraft(enum.SlotGenrePrefer, "话剧")})
	if err == nil {
		t.Fatal("缺少用户身份应返回整调用错误")
	}
	if results != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", results)
	}
	if len(repo.upserts) != 0 {
		t.Fatalf("缺少用户身份不得写库: %+v", repo.upserts)
	}
}

// preference 构造存量偏好
func preference(id string, slot enum.Slot, value string) *entity.UserPreference {
	return &entity.UserPreference{PreferenceId: id, UserId: 1001, Slot: slot, Value: value}
}

// preferenceWithContent 构造带用户原话的存量偏好
func preferenceWithContent(id string, slot enum.Slot, value, content string) *entity.UserPreference {
	return &entity.UserPreference{PreferenceId: id, UserId: 1001, Slot: slot, Value: value, Content: content}
}

// TestForget_ExactMatch 断言同槽位精确命中直接删除
func TestForget_ExactMatch(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preference("p-1", enum.SlotGenrePrefer, "悬疑")},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
		{Slot: enum.SlotArtistAvoid, Value: ""},
	})
	if len(results) != 1 || results[0].Deleted != 3 || results[0].Reason != "" {
		t.Fatalf("应返回删除条数: %+v", results)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotArtistAvoid, value: ""}) {
		t.Fatalf("清空整槽应传空取值: %+v", repo.deletes)
	}
}

// TestForget_ListError 断言读取存量失败时返回整调用错误、无逐项结果且不执行删除
func TestForget_ListError(t *testing.T) {
	repo := &memoryFakeRepo{listErr: errors.New("db down")}
	manager := NewManager(repo, nil, nil)

	results, err := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if err == nil {
		t.Fatal("读取存量失败应返回整调用错误")
	}
	if results != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("读取失败不得执行删除: %+v", repo.deletes)
	}
}

// TestForget_NormalizerError 断言归一端口失败时返回整调用错误、无逐项结果且不执行删除
func TestForget_NormalizerError(t *testing.T) {
	repo := &memoryFakeRepo{data: []*entity.UserPreference{
		{UserId: 1001, Schema: "program", Slot: enum.SlotGenrePrefer, Value: "悬疑", Content: "悬疑片"},
	}}
	portErr := errors.New("program unavailable")
	manager := NewManager(repo, &normalizerFake{err: portErr}, nil)

	results, err := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
		testDraft(enum.SlotGenrePrefer, "悬疑"),
	})
	if !errors.Is(err, portErr) {
		t.Fatalf("归一端口失败应返回整调用错误: %v", err)
	}
	if results != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("归一失败不得删除: %+v", repo.deletes)
	}
}

// TestForget_EmptyUserFails 断言缺少用户身份时返回整调用错误、无逐项结果且不执行删除
func TestForget_EmptyUserFails(t *testing.T) {
	repo := &memoryFakeRepo{}
	manager := NewManager(repo, nil, nil)

	results, err := manager.Forget(context.Background(), 0, []*PreferenceDraft{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
	})
	if err == nil {
		t.Fatal("缺少用户身份应返回整调用错误")
	}
	if results != nil {
		t.Fatalf("整调用失败不应返回逐项结果: %+v", results)
	}
	if len(repo.deletes) != 0 {
		t.Fatalf("缺少用户身份不得执行删除: %+v", repo.deletes)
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑剧"},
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
	wantRequests := [][]*vo.TagNormalizeItem{{{Kind: enum.TagKindGenre, Values: []string{"悬疑剧"}}}}
	if !reflect.DeepEqual(normalizer.requests, wantRequests) {
		t.Fatalf("遗忘应按维度批量归一: %+v", normalizer.requests)
	}
}

// TestForget_MatchBackfillsContent 断言命中后优先回填库中用户原话
func TestForget_MatchBackfillsContent(t *testing.T) {
	repo := &memoryFakeRepo{
		data:       []*entity.UserPreference{preferenceWithContent("p-1", enum.SlotGenrePrefer, "悬疑", "悬疑剧")},
		deleteRows: 1,
	}
	manager := NewManager(repo, nil, nil)

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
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

	results, _ := manager.Forget(context.Background(), 1001, []*PreferenceDraft{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑剧"},
	})
	if len(results) != 1 || results[0].Deleted != 1 || results[0].Reason != "" {
		t.Fatalf("归一不可用应按请求原值命中: %+v", results)
	}
	if len(repo.deletes) != 1 || repo.deletes[0] != (memoryDeleted{slot: enum.SlotGenrePrefer, value: "悬疑剧"}) {
		t.Fatalf("应按请求原值删除: %+v", repo.deletes)
	}
}
