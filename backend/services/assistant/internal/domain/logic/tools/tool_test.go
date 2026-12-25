package tools

import (
	"strings"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/search"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// searchProgramsModelView 测试用模型视图：只保留回答所需事实
type searchProgramsModelView struct {
	ProgramCards []*vo.ProgramCard `json:"programCards,omitempty"`
	Relaxation   *vo.Relaxation    `json:"relaxation"`
}

// searchPayload 断言检索工具结果载荷类型并返回具体载荷
func searchPayload(t *testing.T, out *ToolOutput) *vo.SearchProgramsResult {
	t.Helper()
	payload, ok := out.Result.(*vo.SearchProgramsResult)
	if !ok || payload == nil {
		t.Fatalf("检索工具结果载荷类型不符: %T", out.Result)
	}
	return payload
}

// TestNewToolOutputWithModel_Separation 断言模型视图不含 workingMemory/rankReasons，事件载荷保留
func TestNewToolOutputWithModel_Separation(t *testing.T) {
	result := &vo.SearchProgramsResult{
		ToolPayload:   vo.ToolPayload{Tool: "search_programs"},
		ProgramCards:  []*vo.ProgramCard{{ProgramCardBase: &vo.ProgramCardBase{ProgramId: 1, Title: "节目"}}},
		WorkingMemory: &vo.WorkingMemory{Spec: vo.WorkingMemorySpec{City: []string{"上海"}}},
		RankReasons:   []*vo.RankReason{{ProgramId: 1}},
		Relaxation: &vo.Relaxation{Threshold: 3, Outcome: search.RelaxOutcomeMet, Steps: []*vo.RelaxStep{{
			Dim: "hot_cities", Before: 2, After: 4, Cities: []string{"上海", "苏州"},
		}}},
	}
	out, err := NewToolOutputWithModel(&searchProgramsModelView{
		ProgramCards: result.ProgramCards,
		Relaxation:   result.Relaxation,
	}, result)
	if err != nil {
		t.Fatalf("构造双视图失败: %v", err)
	}
	for _, forbidden := range []string{"workingMemory", "rankReasons"} {
		if strings.Contains(out.ModelView, forbidden) {
			t.Fatalf("模型视图不应包含 %s: %s", forbidden, out.ModelView)
		}
	}
	if !strings.Contains(out.ModelView, `"programId":"1"`) || out.Result != result {
		t.Fatalf("模型视图应保留节目卡且事件视图保留完整载荷: %s", out.ModelView)
	}
	if !strings.Contains(out.ModelView, `"relaxation"`) || !strings.Contains(out.ModelView, `"cities":["上海","苏州"]`) {
		t.Fatalf("模型视图应携带供给调节事实: %s", out.ModelView)
	}
}

// TestNewToolOutputWithModel_Nil 验证空结果与空模型视图被拒绝
func TestNewToolOutputWithModel_Nil(t *testing.T) {
	if _, err := NewToolOutputWithModel(&searchProgramsModelView{}, nil); err == nil {
		t.Fatalf("空结果应返回错误")
	}
	if _, err := NewToolOutputWithModel(nil, &vo.SearchProgramsResult{}); err == nil {
		t.Fatalf("空模型视图应返回错误")
	}
}
