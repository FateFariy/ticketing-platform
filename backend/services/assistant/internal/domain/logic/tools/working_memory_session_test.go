package tools

import (
	"fmt"
	"slices"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// TestSearchPrograms_WorkingMemorySession 表驱动验证运行期会话的并集去重、上限截断与相似推荐不改条件
func TestSearchPrograms_WorkingMemorySession(t *testing.T) {
	type step struct {
		input *SearchProgramsInput
		ids   []int64
		city  string
	}
	cases := []struct {
		name       string
		initial    *vo.WorkingMemory
		maxIds     int
		steps      []step
		wantEvents [][]int64
		wantCity   []string
	}{
		{
			name:   "单轮多次调用并集去重",
			maxIds: adapter.DefaultWorkingMemoryMaxIds,
			steps: []step{
				{input: &SearchProgramsInput{}, ids: []int64{101, 102, 103}},
				{input: &SearchProgramsInput{}, ids: []int64{103, 104, 105}},
			},
			wantEvents: [][]int64{
				{101, 102, 103},
				{101, 102, 103, 104, 105},
			},
			wantCity: nil,
		},
		{
			name:   "超出上限丢弃最早项保留最近展示",
			maxIds: 3,
			initial: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101, 102},
			},
			steps: []step{
				{input: &SearchProgramsInput{City: []string{"上海"}}, ids: []int64{102, 103, 104}},
			},
			wantEvents: [][]int64{{102, 103, 104}},
			wantCity:   []string{"上海"},
		},
		{
			name:   "相似推荐只累计展示 ID 不改持久化条件",
			maxIds: adapter.DefaultWorkingMemoryMaxIds,
			initial: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101},
			},
			steps: []step{
				{input: &SearchProgramsInput{City: []string{"北京"}, ExcludeProgramIds: []int64{101}}, ids: []int64{201, 202, 203}, city: "北京"},
			},
			wantEvents: [][]int64{{101, 201, 202, 203}},
			wantCity:   []string{"上海"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stepIdx := 0
			query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
				current := c.steps[stepIdx]
				stepIdx++
				hits := make([]*vo.ProgramHit, 0, len(current.ids))
				for _, id := range current.ids {
					hit := toolHit(id, []string{"话剧"}, nil)
					if current.city != "" {
						hit.City = current.city
					}
					hits = append(hits, hit)
				}
				return hits, nil
			}}
			tool := newToolForTest(t, query, nil)
			session := adapter.NewWorkingMemorySession(c.initial, c.maxIds)
			ctx := adapter.WithWorkingMemorySession(toolTestCtx(), session)
			for i, st := range c.steps {
				out, err := tool.Invoke(ctx, st.input)
				if err != nil {
					t.Fatalf("第 %d 次检索失败: %v", i+1, err)
				}
				got := searchPayload(t, out).WorkingMemory.SearchedProgramIds
				if !slices.Equal(got, c.wantEvents[i]) {
					t.Fatalf("第 %d 次事件侧累积 ID 不符: got %v want %v", i+1, got, c.wantEvents[i])
				}
			}
			candidate, ok := session.CommitCandidate(fmt.Sprintf("t-%d", len(c.steps)))
			if !ok {
				t.Fatal("成功收口应产出可提交的工作记忆候选")
			}
			if !slices.Equal(candidate.Spec.City, c.wantCity) {
				t.Fatalf("持久化条件不符: got %v want %v", candidate.Spec.City, c.wantCity)
			}
			if !slices.Equal(candidate.SearchedProgramIds, c.wantEvents[len(c.wantEvents)-1]) {
				t.Fatalf("候选累积 ID 不符: got %v want %v", candidate.SearchedProgramIds, c.wantEvents[len(c.wantEvents)-1])
			}
		})
	}
}
