package tools

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// rememberPayload 断言记忆写入工具结果载荷类型并返回具体载荷
func rememberPayload(t *testing.T, out *ToolOutput) *vo.RememberPreferenceResult {
	t.Helper()
	payload, ok := out.Result.(*vo.RememberPreferenceResult)
	if !ok || payload == nil {
		t.Fatalf("记忆写入结果载荷类型不符: %T", out.Result)
	}
	return payload
}

// rememberFakeManager 记忆写入端口替身：记录批量写入入参并返回逐项结果
type rememberFakeManager struct {
	calls   int                             // 写入调用次数
	userId  int64                           // 最近一次用户标识
	drafts  []*memory.PreferenceDraft       // 最近一次写入条目
	results []*memory.PreferenceWriteResult // 非空时按预设结果返回
	err     error                           // 非 nil 时模拟整调用失败
}

var _ memory.PreferenceWriter = (*rememberFakeManager)(nil)

// Write 记录批量写入入参，缺省按全部写入成功返回逐项结果
func (f *rememberFakeManager) Write(_ context.Context, userId int64, drafts []*memory.PreferenceDraft) ([]*memory.PreferenceWriteResult, error) {
	f.calls++
	f.userId = userId
	f.drafts = drafts
	if f.err != nil {
		return nil, f.err
	}
	if f.results != nil {
		return f.results, nil
	}
	results := make([]*memory.PreferenceWriteResult, len(drafts))
	for i, draft := range drafts {
		results[i] = &memory.PreferenceWriteResult{Slot: draft.Slot, Value: utils.Trim(draft.Value), Written: true}
	}
	return results, nil
}

// Forget 记忆写入用例不执行删除
func (f *rememberFakeManager) Forget(_ context.Context, _ int64, _ []*memory.PreferenceDraft) ([]*memory.PreferenceForgetResult, error) {
	return nil, nil
}

// TestRememberPreference_BatchWritten 断言一次调用批量写入多个槽位的多个取值并逐项回传结果
func TestRememberPreference_BatchWritten(t *testing.T) {
	manager := &rememberFakeManager{}
	tool := NewRememberPreferenceTool(manager)

	out, err := tool.Invoke(toolTestCtx(), &RememberPreferenceInput{Items: []*RememberPreferenceItem{
		{Slot: " genre_prefer ", Value: " 悬疑 "},
		{Slot: "genre_prefer", Value: "话剧"},
		{Slot: "genre_avoid", Value: "恐怖"},
	}})
	if err != nil {
		t.Fatalf("批量写入不应返回错误: %v", err)
	}
	if manager.calls != 1 || manager.userId != 1001 || len(manager.drafts) != 3 {
		t.Fatalf("批量写入入参不符: calls=%d userId=%d drafts=%d", manager.calls, manager.userId, len(manager.drafts))
	}
	if manager.drafts[0].Slot != enum.SlotGenrePrefer || manager.drafts[0].Value != "悬疑" {
		t.Fatalf("首条写入内容不符: %+v", manager.drafts[0])
	}
	if manager.drafts[2].Slot != enum.SlotGenreAvoid {
		t.Fatalf("负向槽位内容不符: %+v", manager.drafts[2])
	}
	payload := rememberPayload(t, out)
	if payload.Tool != rememberPreferenceToolName || payload.Truncated || len(payload.Items) != 3 {
		t.Fatalf("结构化结果不符: %+v", payload)
	}
	if payload.Items[0].Slot != "genre_prefer" || payload.Items[0].Value != "悬疑" || !payload.Items[0].Written {
		t.Fatalf("首条结果不符: %+v", payload.Items[0])
	}
	if !strings.Contains(out.ModelView, `"written":true`) || !strings.Contains(out.ModelView, `"truncated":false`) {
		t.Fatalf("模型视图不符: %s", out.ModelView)
	}
}

// TestRememberPreference_PerItemFailure 断言逐项结果携带未命中与非法槽位的原因
func TestRememberPreference_PerItemFailure(t *testing.T) {
	manager := &rememberFakeManager{results: []*memory.PreferenceWriteResult{
		{Slot: enum.SlotGenrePrefer, Value: "悬疑", Written: true},
		{Slot: enum.SlotGenreAvoid, Value: "恐怖", Written: false, Reason: memory.PreferenceWriteReasonNotMatched},
		{Slot: enum.SlotCity, Value: "上海", Written: false, Reason: memory.PreferenceWriteReasonInvalidSlot},
	}}
	tool := NewRememberPreferenceTool(manager)

	out, err := tool.Invoke(toolTestCtx(), &RememberPreferenceInput{Items: []*RememberPreferenceItem{
		{Slot: "genre_prefer", Value: "悬疑"},
		{Slot: "genre_avoid", Value: "恐怖"},
		{Slot: "city", Value: "上海"},
	}})
	if err != nil {
		t.Fatalf("逐项失败不应使工具整体报错: %v", err)
	}
	payload := rememberPayload(t, out)
	if len(payload.Items) != 3 {
		t.Fatalf("逐项结果条数不符: %d", len(payload.Items))
	}
	if payload.Items[1].Written || payload.Items[1].Reason != memory.PreferenceWriteReasonNotMatched {
		t.Fatalf("未命中项结果不符: %+v", payload.Items[1])
	}
	if payload.Items[2].Written || payload.Items[2].Reason != memory.PreferenceWriteReasonInvalidSlot {
		t.Fatalf("非法槽位项结果不符: %+v", payload.Items[2])
	}
	if !strings.Contains(out.ModelView, `"reason":"not_matched"`) {
		t.Fatalf("模型视图应说明失败原因: %s", out.ModelView)
	}
}

// TestRememberPreference_WriteError 断言整调用失败原样上抛且不产出结果
func TestRememberPreference_WriteError(t *testing.T) {
	wantErr := errors.New("记忆服务不可用")
	tool := NewRememberPreferenceTool(&rememberFakeManager{err: wantErr})

	out, err := tool.Invoke(toolTestCtx(), &RememberPreferenceInput{Items: []*RememberPreferenceItem{
		{Slot: "genre_prefer", Value: "悬疑"},
	}})
	if !errors.Is(err, wantErr) {
		t.Fatalf("整调用错误应原样上抛: %v", err)
	}
	if out != nil {
		t.Fatalf("整调用失败不应产出结果: %+v", out)
	}
}

// TestRememberPreference_Truncated 断言超过 10 条只处理前 10 条并标记截断
func TestRememberPreference_Truncated(t *testing.T) {
	manager := &rememberFakeManager{}
	tool := NewRememberPreferenceTool(manager)

	items := make([]*RememberPreferenceItem, 0, 12)
	for i := 0; i < 12; i++ {
		items = append(items, &RememberPreferenceItem{Slot: "genre_prefer", Value: "话剧"})
	}
	out, err := tool.Invoke(toolTestCtx(), &RememberPreferenceInput{Items: items})
	if err != nil {
		t.Fatalf("超限不应返回错误: %v", err)
	}
	if manager.calls != 1 || len(manager.drafts) != maxPreferenceItems {
		t.Fatalf("应只处理前 %d 条: drafts=%d", maxPreferenceItems, len(manager.drafts))
	}
	payload := rememberPayload(t, out)
	if !payload.Truncated || len(payload.Items) != maxPreferenceItems {
		t.Fatalf("应标记截断且结果条数为上限: %+v", payload)
	}
	if !strings.Contains(out.ModelView, `"truncated":true`) {
		t.Fatalf("模型视图应标记截断: %s", out.ModelView)
	}
}

// TestRememberPreference_EmptyItems 断言 items 为空或缺失返回参数错误且不触碰写入端口
func TestRememberPreference_EmptyItems(t *testing.T) {
	cases := []struct {
		name string
		in   *RememberPreferenceInput
	}{
		{name: "空条目", in: &RememberPreferenceInput{}},
		{name: "空数组", in: &RememberPreferenceInput{Items: []*RememberPreferenceItem{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manager := &rememberFakeManager{}
			tool := NewRememberPreferenceTool(manager)

			out, err := tool.Invoke(toolTestCtx(), tc.in)
			if !errors.Is(err, common.ErrInvalidParam) {
				t.Fatalf("应返回参数错误，实际 err=%v", err)
			}
			if out != nil {
				t.Fatalf("空条目不应产出结果: %+v", out)
			}
			if manager.calls != 0 {
				t.Fatalf("空条目不得调用写入: %d", manager.calls)
			}
		})
	}
}
