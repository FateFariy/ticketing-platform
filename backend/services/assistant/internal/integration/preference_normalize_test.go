package integration

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// TestPreferenceNormalizeScenarios 验证归一三条链路：
// 规范值与请求值不同时按规范值入库并回填、负向无候选保留原值、归一不可用时该维度整批返回写入失败。
func TestPreferenceNormalizeScenarios(t *testing.T) {
	repo := &memoryE2EPreferenceRepo{}
	normalizer := &memoryE2ENormalizer{
		candidates: map[string][]string{
			"恐怖片":   {"恐怖"},
			"话剧":    {"话剧"},
			"上海大剧院": {"上海大剧院"},
		},
		failing: map[string]bool{"悬疑": true},
	}
	manager := memory.NewManager(repo, normalizer, nil)
	ctx := adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: memoryE2EConversationId,
		UserId:         memoryE2EUserId,
	})

	rememberTool := tools.NewRememberPreferenceTool(manager)
	out, err := rememberTool.Invoke(ctx, &tools.RememberPreferenceInput{Items: []*tools.RememberPreferenceItem{
		{Slot: string(enum.SlotGenrePrefer), Value: "恐怖片"},
		{Slot: string(enum.SlotGenreAvoid), Value: "惊悚"},
		{Slot: string(enum.SlotGenrePrefer), Value: "话剧"},
		{Slot: string(enum.SlotVenuePrefer), Value: "上海大剧院"},
		{Slot: string(enum.SlotArtistPrefer), Value: "悬疑"},
	}})
	if err != nil {
		t.Fatalf("批量写入失败: %v", err)
	}
	payload := memoryE2ERememberPayload(t, out)
	if payload.Truncated || len(payload.Items) != 5 {
		t.Fatalf("应返回 5 项且未截断: %+v", payload)
	}

	wantItems := []struct {
		value  string
		reason string
	}{
		{value: "恐怖", reason: ""},
		{value: "惊悚", reason: ""},
		{value: "话剧", reason: ""},
		{value: "上海大剧院", reason: ""},
		{value: "悬疑", reason: memory.PreferenceWriteReasonWriteFailed},
	}
	for i, want := range wantItems {
		if payload.Items[i].Value != want.value || payload.Items[i].Reason != want.reason {
			t.Fatalf("第 %d 项结果不符: %+v", i, payload.Items[i])
		}
		if want.reason == "" && !payload.Items[i].Written {
			t.Fatalf("第 %d 项应写入成功: %+v", i, payload.Items[i])
		}
		if want.reason != "" && payload.Items[i].Written {
			t.Fatalf("第 %d 项不应写入: %+v", i, payload.Items[i])
		}
	}

	if got := normalizer.callCount(); got != 5 {
		t.Fatalf("应归一 5 个取值，实际 %d", got)
	}
	wantKinds := []enum.TagKind{
		enum.TagKindGenre, enum.TagKindGenre, enum.TagKindGenre, enum.TagKindVenue, enum.TagKindArtist,
	}
	var gotKinds []enum.TagKind
	for _, request := range normalizer.requestsSnapshot() {
		for range request.values {
			gotKinds = append(gotKinds, request.kind)
		}
	}
	slices.Sort(gotKinds)
	slices.Sort(wantKinds)
	if !reflect.DeepEqual(gotKinds, wantKinds) {
		t.Fatalf("维度翻译不符: got %v, want %v", gotKinds, wantKinds)
	}
	if got := repo.count(memoryE2EUserId); got != 4 {
		t.Fatalf("归一失败项不落库，应写入 4 条，实际 %d", got)
	}
	if !repo.contains(memoryE2EUserId, enum.SlotGenrePrefer, "恐怖") {
		t.Fatal("应按目录规范值「恐怖」入库")
	}
	if repo.contains(memoryE2EUserId, enum.SlotGenrePrefer, "恐怖片") {
		t.Fatal("不应按请求原值「恐怖片」入库")
	}
	if !repo.contains(memoryE2EUserId, enum.SlotGenreAvoid, "惊悚") {
		t.Fatal("负向无候选应保留原值入库")
	}
}

// contains 判断仓储是否含指定槽位与取值的偏好
func (r *memoryE2EPreferenceRepo) contains(userId int64, slot enum.Slot, value string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.data {
		if existing.UserId == userId && existing.Slot == slot && existing.Value == value {
			return true
		}
	}
	return false
}

// TestPreferenceNormalizeUnavailableKeepsOthers 断言归一不可用只让该维度整批失败，其他维度照常写入
func TestPreferenceNormalizeUnavailableKeepsOthers(t *testing.T) {
	repo := &memoryE2EPreferenceRepo{}
	normalizer := &memoryE2ENormalizer{
		candidates: map[string][]string{"上海大剧院": {"上海大剧院"}},
		failing:    map[string]bool{"悬疑": true},
	}
	manager := memory.NewManager(repo, normalizer, nil)
	ctx := adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: memoryE2EConversationId,
		UserId:         memoryE2EUserId,
	})

	rememberTool := tools.NewRememberPreferenceTool(manager)
	out, err := rememberTool.Invoke(ctx, &tools.RememberPreferenceInput{Items: []*tools.RememberPreferenceItem{
		{Slot: string(enum.SlotGenrePrefer), Value: "悬疑"},
		{Slot: string(enum.SlotVenuePrefer), Value: "上海大剧院"},
	}})
	if err != nil {
		t.Fatalf("批量写入失败: %v", err)
	}
	payload := memoryE2ERememberPayload(t, out)
	if payload.Items[0].Reason != memory.PreferenceWriteReasonWriteFailed {
		t.Fatalf("归一不可用应标记写入失败: %+v", payload.Items[0])
	}
	if !payload.Items[1].Written {
		t.Fatalf("其他维度应照常写入: %+v", payload.Items[1])
	}
	if got := repo.count(memoryE2EUserId); got != 1 {
		t.Fatalf("应只写入 1 条，实际 %d", got)
	}
}
