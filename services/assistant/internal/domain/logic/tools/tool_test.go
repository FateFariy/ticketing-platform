package tools

import (
	"strings"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// searchProgramsModelView 测试用模型视图：只保留回答所需事实
type searchProgramsModelView struct {
	ProgramCards []*vo.ProgramCard `json:"programCards,omitempty"`
	Relaxed      []string          `json:"relaxed,omitempty"`
}

// TestNewToolOutputWithModel_Separation 断言模型视图不含 appliedSpec/rankReasons/normalized，事件载荷保留
func TestNewToolOutputWithModel_Separation(t *testing.T) {
	normalized := false
	result := &vo.ToolResultMessage{
		Tool:         "search_programs",
		ProgramCards: []*vo.ProgramCard{{ProgramId: 1, Title: "节目"}},
		AppliedSpec:  &vo.AppliedSpec{Spec: vo.AppliedSearchSpec{City: "上海"}},
		RankReasons:  []*vo.RankReason{{ProgramId: 1}},
		Relaxed:      []string{"city_ring"},
		Normalized:   &normalized,
	}
	out, err := NewToolOutputWithModel(result, &searchProgramsModelView{
		ProgramCards: result.ProgramCards,
		Relaxed:      result.Relaxed,
	})
	if err != nil {
		t.Fatalf("构造双视图失败: %v", err)
	}
	for _, forbidden := range []string{"appliedSpec", "rankReasons", "normalized"} {
		if strings.Contains(out.ModelView, forbidden) {
			t.Fatalf("模型视图不应包含 %s: %s", forbidden, out.ModelView)
		}
	}
	if !strings.Contains(out.ModelView, `"programId":1`) || out.Result != result {
		t.Fatalf("模型视图应保留节目卡且事件视图保持全量: %s", out.ModelView)
	}
}

// TestNewToolOutputWithModel_Nil 验证空结果与空模型视图被拒绝
func TestNewToolOutputWithModel_Nil(t *testing.T) {
	if _, err := NewToolOutputWithModel(nil, &searchProgramsModelView{}); err == nil {
		t.Fatalf("空结果应返回错误")
	}
	if _, err := NewToolOutputWithModel(&vo.ToolResultMessage{}, nil); err == nil {
		t.Fatalf("空模型视图应返回错误")
	}
}
