package search

import (
	"context"
	"slices"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// runSearchTestSpec 构造只带城市与类型正向标签的规格，用于阈值供给分支
func runSearchTestSpec() *SearchSpec {
	return &SearchSpec{
		City: "上海",
		Tags: []vo.TagCondition{{
			TagInput: vo.TagInput{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude},
			Source:   enum.TagSourceConversation,
		}},
	}
}

// TestOrchestrator_RunSearchThreshold 覆盖初始达标、翻倍达标、翻倍后进入放宽与放宽耗尽四条分支
func TestOrchestrator_RunSearchThreshold(t *testing.T) {
	tests := []struct {
		name        string
		metro       map[string][]string
		respond     func(*vo.ProgramQuery) ([]*vo.ProgramHit, error)
		wantCalls   int
		wantOutcome string
		wantDims    []string
		wantPassed  int
	}{
		{
			name: "初始达标",
			respond: func(*vo.ProgramQuery) ([]*vo.ProgramHit, error) {
				return relaxHits(1, 2, 3, 4), nil
			},
			wantCalls:   1,
			wantOutcome: vo.RelaxOutcomeMet,
			wantPassed:  4,
		},
		{
			name: "翻倍重查达标",
			respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
				if q.PageSize == 40 {
					return relaxHits(1, 2, 3, 4), nil
				}
				return relaxHits(1, 2), nil
			},
			wantCalls:   2,
			wantOutcome: vo.RelaxOutcomeMet,
			wantPassed:  4,
		},
		{
			name: "翻倍后仍不足进入放宽",
			respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
				if q.PageSize == 40 || len(q.IncludeTags) > 0 {
					return relaxHits(1, 2), nil
				}
				return relaxHits(1, 2, 3), nil
			},
			wantCalls:   3,
			wantOutcome: vo.RelaxOutcomeMet,
			wantDims:    []string{relaxGenrePreference},
			wantPassed:  3,
		},
		{
			name:  "放宽耗尽",
			metro: map[string][]string{"上海": {"苏州"}},
			respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
				if q.City == "苏州" {
					return nil, nil
				}
				return relaxHits(1, 2), nil
			},
			wantCalls:   5,
			wantOutcome: vo.RelaxOutcomeExhausted,
			wantDims:    []string{relaxGenrePreference, relaxCityRing},
			wantPassed:  2,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query := &relaxFakeQuery{respond: testCase.respond}
			orchestrator := &Orchestrator{
				Query:          query,
				filter:         NewConstraintFilter(),
				relaxer:        NewRelaxer(3, testCase.metro),
				SearchLimit:    20,
				SearchMaxLimit: 50,
				MinResults:     3,
			}

			passed, relaxation, err := orchestrator.runSearch(context.Background(), runSearchTestSpec(), relaxTestNow, 3)
			if err != nil {
				t.Fatalf("检索失败: %v", err)
			}
			if got := len(query.calls()); got != testCase.wantCalls {
				t.Fatalf("检索次数不符: got %d want %d", got, testCase.wantCalls)
			}
			if len(passed) != testCase.wantPassed {
				t.Fatalf("通过条数不符: got %d want %d", len(passed), testCase.wantPassed)
			}
			if relaxation.Threshold != 3 || relaxation.Outcome != testCase.wantOutcome {
				t.Fatalf("放宽事实不符: %+v", relaxation)
			}
			if got := relaxStepDims(relaxation.Steps); !slices.Equal(got, testCase.wantDims) {
				t.Fatalf("放宽维度不符: got %v want %v", got, testCase.wantDims)
			}
		})
	}
}

// TestOrchestrator_CityMatchPushdown 断言检索下推与允许城市都取城市的内部匹配值
func TestOrchestrator_CityMatchPushdown(t *testing.T) {
	query := &relaxFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return relaxHits(1, 2, 3), nil
	}}
	orchestrator := &Orchestrator{
		Query:          query,
		filter:         NewConstraintFilter(),
		relaxer:        NewRelaxer(0, nil),
		SearchLimit:    20,
		SearchMaxLimit: 50,
		MinResults:     3,
	}
	spec := &SearchSpec{City: "上海市", CityMatch: "上海"}

	passed, _, err := orchestrator.runSearch(context.Background(), spec, relaxTestNow, 3)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	calls := query.calls()
	if len(calls) != 1 || calls[0].City != "上海" {
		t.Fatalf("检索入参应使用城市规范值: %+v", calls)
	}
	// 允许城市同样取规范值，命中城市为「上海」的节目应保留
	if len(passed) != 3 {
		t.Fatalf("城市匹配值未用于本地过滤: got %d", len(passed))
	}
}
