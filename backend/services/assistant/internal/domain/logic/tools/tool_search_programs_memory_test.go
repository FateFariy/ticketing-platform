package tools

import (
	"context"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// searchFakeMemory 记忆读取端口替身，返回固定投影标签
type searchFakeMemory struct {
	tags  []vo.TagCondition
	calls int
}

var _ memory.PreferenceReader = (*searchFakeMemory)(nil)

func (f *searchFakeMemory) Recall(_ context.Context, _ int64) string { return "" }

func (f *searchFakeMemory) Tags(_ context.Context, _ int64) []vo.TagCondition {
	f.calls++
	return f.tags
}

// memoryTag 构造记忆来源标签
func memoryTag(kind enum.TagKind, value string, polarity enum.TagPolarity) vo.TagCondition {
	return vo.TagCondition{
		TagInput: vo.TagInput{Kind: kind, Value: value, Polarity: polarity},
		Source:   enum.TagSourceMemory,
	}
}

// findTag 在标签列表中查找指定维度、取值与极性
func findTag(tags []vo.TagCondition, kind enum.TagKind, value string, polarity enum.TagPolarity) *vo.TagCondition {
	for i := range tags {
		tag := tags[i]
		if tag.Kind == kind && tag.Value == value && tag.Polarity == polarity {
			return &tags[i]
		}
	}
	return nil
}

// TestSearchPrograms_MemoryFillEmpty 验证记忆正向补空、上报来源并避免把记忆标签固化进基线
func TestSearchPrograms_MemoryFillEmpty(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{toolHit(1, []string{"悬疑"}, nil)}, nil
	}}
	tool, baseline := newToolWithMemoryForTest(t, query, &searchFakeMemory{tags: []vo.TagCondition{
		memoryTag(enum.TagKindGenre, "悬疑", enum.TagPolarityInclude),
	}})

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	tag := findTag(result.AppliedSpec.Spec.Tags, enum.TagKindGenre, "悬疑", enum.TagPolarityInclude)
	if tag == nil || tag.Source != enum.TagSourceMemory {
		t.Fatalf("应在生效规格中补入记忆来源的类型标签: %+v", result.AppliedSpec.Spec.Tags)
	}
	saved := baseline.data["conv-1"]
	if saved == nil {
		t.Fatal("实际检索后必须写基线")
	}
	if tag := findTag(saved.Spec.Tags, enum.TagKindGenre, "悬疑", enum.TagPolarityInclude); tag != nil {
		t.Fatalf("记忆标签不应固化进会话基线: %+v", saved.Spec.Tags)
	}
}

// TestSearchPrograms_MemoryOverriddenByTurn 验证本轮显式条件优先，不重复补入记忆值
func TestSearchPrograms_MemoryOverriddenByTurn(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil)}, nil
	}}
	tool, _ := newToolWithMemoryForTest(t, query, &searchFakeMemory{tags: []vo.TagCondition{
		memoryTag(enum.TagKindGenre, "悬疑", enum.TagPolarityInclude),
	}})

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{Tags: []vo.TagInput{{
		Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude,
	}}})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if tag := findTag(result.AppliedSpec.Spec.Tags, enum.TagKindGenre, "悬疑", enum.TagPolarityInclude); tag != nil {
		t.Fatalf("本轮已显式给出类型时不应再补记忆值: %+v", result.AppliedSpec.Spec.Tags)
	}
	if tag := findTag(result.AppliedSpec.Spec.Tags, enum.TagKindGenre, "话剧", enum.TagPolarityInclude); tag == nil || tag.Source != enum.TagSourceConversation {
		t.Fatalf("应保留本轮显式类型: %+v", result.AppliedSpec.Spec.Tags)
	}
}

// TestSearchPrograms_MemoryAvoidFiltered 验证记忆避雷标签本地过滤且不下推
func TestSearchPrograms_MemoryAvoidFiltered(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{
			toolHit(1, []string{"恐怖"}, nil),
			toolHit(2, []string{"话剧"}, nil),
		}, nil
	}}
	tool, _ := newToolWithMemoryForTest(t, query, &searchFakeMemory{tags: []vo.TagCondition{
		memoryTag(enum.TagKindGenre, "恐怖", enum.TagPolarityExclude),
	}})

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 1 || result.ProgramCards[0].ProgramId != 2 {
		t.Fatalf("记忆排除类型应被本地过滤: %+v", result.ProgramCards)
	}
	if tag := findTag(result.AppliedSpec.Spec.Tags, enum.TagKindGenre, "恐怖", enum.TagPolarityExclude); tag == nil || tag.Source != enum.TagSourceMemory {
		t.Fatalf("生效规格应包含记忆排除标签: %+v", result.AppliedSpec.Spec.Tags)
	}
	for _, q := range query.queries {
		if findTag(q.IncludeTags, enum.TagKindGenre, "恐怖", enum.TagPolarityInclude) != nil {
			t.Fatalf("排除标签不应下推为 include: %+v", q.IncludeTags)
		}
	}
}

// TestSearchPrograms_MemoryArtistOnlyRanks 验证艺人正向偏好只参与排序，不生成检索条件
func TestSearchPrograms_MemoryArtistOnlyRanks(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{
			toolHit(1, []string{"话剧"}, []string{"周深"}),
			toolHit(2, []string{"音乐会"}, nil),
		}, nil
	}}
	tool, _ := newToolWithMemoryForTest(t, query, &searchFakeMemory{tags: []vo.TagCondition{
		memoryTag(enum.TagKindArtist, "周深", enum.TagPolarityInclude),
	}})

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if tag := findTag(result.AppliedSpec.Spec.Tags, enum.TagKindArtist, "周深", enum.TagPolarityInclude); tag == nil || tag.Source != enum.TagSourceMemory {
		t.Fatalf("艺人记忆偏好应保留在生效规格供排序消费: %+v", result.AppliedSpec.Spec.Tags)
	}
	for _, q := range query.queries {
		if findTag(q.IncludeTags, enum.TagKindArtist, "周深", enum.TagPolarityInclude) != nil {
			t.Fatalf("艺人记忆偏好不应下推为检索条件: %+v", q.IncludeTags)
		}
	}
	reasons := make(map[int64]*vo.RankReason, len(result.RankReasons))
	for _, reason := range result.RankReasons {
		reasons[reason.ProgramId] = reason
	}
	if reason := reasons[1]; reason == nil || reason.Preference.IsZero() {
		t.Fatalf("命中艺人偏好的节目应有偏好加分: %+v", reasons[1])
	}
	if reason := reasons[2]; reason == nil || !reason.Preference.IsZero() {
		t.Fatalf("未命中艺人偏好的节目不应有偏好加分: %+v", reasons[2])
	}
}

// TestSearchPrograms_MemoryDisabled 验证记忆端口为空时行为与之前一致
func TestSearchPrograms_MemoryDisabled(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.AppliedSpec.Spec.Tags) != 0 {
		t.Fatalf("记忆关闭时不应补入标签: %+v", result.AppliedSpec.Spec.Tags)
	}
}
