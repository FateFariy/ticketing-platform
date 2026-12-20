package tools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// forgetPayload 断言遗忘工具结果载荷类型并返回具体载荷
func forgetPayload(t *testing.T, out *ToolOutput) *vo.ForgetPreferenceResult {
	t.Helper()
	payload, ok := out.Result.(*vo.ForgetPreferenceResult)
	if !ok || payload == nil {
		t.Fatalf("遗忘结果载荷类型不符: %T", out.Result)
	}
	return payload
}

// forgetFakeManager 记忆端口替身：记录批量删除入参并返回逐项结果
type forgetFakeManager struct {
	calls   int                              // 遗忘调用次数
	userId  int64                            // 最近一次用户标识
	items   []*memory.PreferenceDraft        // 最近一次遗忘条目
	results []*memory.PreferenceForgetResult // 非空时按预设结果返回
	err     error                            // 非 nil 时模拟整调用失败
}

var _ memory.PreferenceWriter = (*forgetFakeManager)(nil)

// Write 遗忘用例不执行写入
func (f *forgetFakeManager) Write(_ context.Context, _ int64, _ []*memory.PreferenceDraft) ([]*memory.PreferenceWriteResult, error) {
	return nil, nil
}

// Forget 记录批量删除入参，缺省按每项删除 1 条返回
func (f *forgetFakeManager) Forget(_ context.Context, userId int64, items []*memory.PreferenceDraft) ([]*memory.PreferenceForgetResult, error) {
	f.calls++
	f.userId = userId
	f.items = items
	if f.err != nil {
		return nil, f.err
	}
	if f.results != nil {
		return f.results, nil
	}
	results := make([]*memory.PreferenceForgetResult, len(items))
	for i, item := range items {
		results[i] = &memory.PreferenceForgetResult{Slot: item.Slot, Value: utils.Trim(item.Value), Deleted: 1}
	}
	return results, nil
}

// TestForgetPreference_BatchItems 断言一次调用批量删除多个槽位的多个取值并逐项回传删除条数
func TestForgetPreference_BatchItems(t *testing.T) {
	manager := &forgetFakeManager{}
	tool := NewForgetPreferenceTool(manager)

	out, err := tool.Invoke(toolTestCtx(), &ForgetPreferenceInput{Items: []*ForgetPreferenceItem{
		{Slot: " genre_prefer ", Value: " 悬疑 "},
		{Slot: "genre_avoid", Value: "话剧"},
		{Slot: "artist_avoid", Value: "   "},
	}})
	if err != nil {
		t.Fatalf("批量删除不应返回错误: %v", err)
	}
	if manager.calls != 1 || manager.userId != 1001 || len(manager.items) != 3 {
		t.Fatalf("批量删除入参不符: calls=%d userId=%d items=%d", manager.calls, manager.userId, len(manager.items))
	}
	if manager.items[0].Slot != enum.SlotGenrePrefer || manager.items[0].Value != "悬疑" {
		t.Fatalf("首条删除内容不符: %+v", manager.items[0])
	}
	if !strings.Contains(out.ModelView, `"deleted":1`) {
		t.Fatalf("模型视图应含逐项删除条数: %s", out.ModelView)
	}
	payload := forgetPayload(t, out)
	if payload.Tool != forgetPreferenceToolName || payload.Truncated || len(payload.Items) != 3 {
		t.Fatalf("结构化结果不符: %+v", payload)
	}
	if payload.Items[0].Slot != "genre_prefer" || payload.Items[0].Value != "悬疑" || payload.Items[0].Deleted != 1 {
		t.Fatalf("首条结果不符: %+v", payload.Items[0])
	}
}

// TestForgetPreference_MatchedAndAmbiguous 断言逐项结果回填实际删除值与多命中标记
func TestForgetPreference_MatchedAndAmbiguous(t *testing.T) {
	manager := &forgetFakeManager{results: []*memory.PreferenceForgetResult{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑", Deleted: 1, MatchedValue: "悬疑剧"},
		{Slot: enum.SlotGenreAvoid, Value: "恐怖", Deleted: 0, Ambiguous: true},
		{Slot: enum.SlotCity, Value: "上海", Reason: memory.PreferenceForgetReasonInvalidSlot},
	}}
	tool := NewForgetPreferenceTool(manager)

	out, err := tool.Invoke(toolTestCtx(), &ForgetPreferenceInput{Items: []*ForgetPreferenceItem{
		{Slot: "genre_prefer", Value: "悬疑"},
		{Slot: "genre_avoid", Value: "恐怖"},
		{Slot: "city", Value: "上海"},
	}})
	if err != nil {
		t.Fatalf("逐项失败不应使工具整体报错: %v", err)
	}
	payload := forgetPayload(t, out)
	if payload.Items[0].MatchedValue != "悬疑剧" {
		t.Fatalf("唯一包含命中应回填实际删除值: %+v", payload.Items[0])
	}
	if !payload.Items[1].Ambiguous || payload.Items[1].Deleted != 0 {
		t.Fatalf("多命中项应标记 ambiguous 且不删除: %+v", payload.Items[1])
	}
	if payload.Items[2].Reason != memory.PreferenceForgetReasonInvalidSlot {
		t.Fatalf("非法槽位项应标记原因: %+v", payload.Items[2])
	}
}

// TestForgetPreference_ForgetError 断言整调用失败原样上抛且不产出结果
func TestForgetPreference_ForgetError(t *testing.T) {
	wantErr := errors.New("记忆服务不可用")
	tool := NewForgetPreferenceTool(&forgetFakeManager{err: wantErr})

	out, err := tool.Invoke(toolTestCtx(), &ForgetPreferenceInput{Items: []*ForgetPreferenceItem{
		{Slot: "genre_prefer", Value: "悬疑"},
	}})
	if !errors.Is(err, wantErr) {
		t.Fatalf("整调用错误应原样上抛: %v", err)
	}
	if out != nil {
		t.Fatalf("整调用失败不应产出结果: %+v", out)
	}
}

// TestForgetPreference_Truncated 断言超过 10 条只处理前 10 条并标记截断
func TestForgetPreference_Truncated(t *testing.T) {
	manager := &forgetFakeManager{}
	tool := NewForgetPreferenceTool(manager)

	items := make([]*ForgetPreferenceItem, 0, 12)
	for i := 0; i < 12; i++ {
		items = append(items, &ForgetPreferenceItem{Slot: "genre_prefer", Value: "话剧"})
	}
	out, err := tool.Invoke(toolTestCtx(), &ForgetPreferenceInput{Items: items})
	if err != nil {
		t.Fatalf("超限不应返回错误: %v", err)
	}
	if manager.calls != 1 || len(manager.items) != maxPreferenceItems {
		t.Fatalf("应只处理前 %d 条: items=%d", maxPreferenceItems, len(manager.items))
	}
	payload := forgetPayload(t, out)
	if !payload.Truncated || len(payload.Items) != maxPreferenceItems {
		t.Fatalf("应标记截断且结果条数为上限: %+v", payload)
	}
}

// TestForgetPreference_EmptyItems 断言 items 为空或缺失返回 6007 且不产生删除调用
func TestForgetPreference_EmptyItems(t *testing.T) {
	cases := []struct {
		name string
		in   *ForgetPreferenceInput
	}{
		{name: "空条目", in: &ForgetPreferenceInput{}},
		{name: "空数组", in: &ForgetPreferenceInput{Items: []*ForgetPreferenceItem{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := &forgetFakeManager{}
			tool := NewForgetPreferenceTool(manager)

			out, err := tool.Invoke(toolTestCtx(), tc.in)
			if !errors.Is(err, errorx.ErrSlotRequired) {
				t.Fatalf("应返回 6007，实际 err=%v", err)
			}
			if out != nil {
				t.Fatalf("空条目不应产出结果: %+v", out)
			}
			if manager.calls != 0 {
				t.Fatalf("空条目不得调用删除，实际 %d 次", manager.calls)
			}
		})
	}
}
