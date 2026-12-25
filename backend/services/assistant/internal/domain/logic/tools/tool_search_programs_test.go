package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/search"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

var toolTestNow = time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))

// toolFakeQuery 检索端口替身：记录入参并按入参返回结果
type toolFakeQuery struct {
	queries []*vo.ProgramQuery
	respond func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error)
}

var _ adapter.ProgramQueryClient = (*toolFakeQuery)(nil)

func (f *toolFakeQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	clone := *q
	f.queries = append(f.queries, &clone)
	if f.respond == nil {
		return nil, nil
	}
	hits, err := f.respond(q)
	if err != nil || len(q.ExcludeProgramIds) == 0 {
		return hits, err
	}
	kept := make([]*vo.ProgramHit, 0, len(hits))
	for _, hit := range hits {
		if !slices.Contains(q.ExcludeProgramIds, hit.ProgramId) {
			kept = append(kept, hit)
		}
	}
	return kept, nil
}

func (f *toolFakeQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *toolFakeQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// toolTestWeights 与默认配置一致的七项权重
func toolTestWeights() *search.RankWeights {
	return &search.RankWeights{
		Relevance:    common.RequireFromString("0.35"),
		Favorite:     common.RequireFromString("0.15"),
		History:      common.RequireFromString("0.12"),
		Preference:   common.RequireFromString("0.08"),
		Availability: common.RequireFromString("0.20"),
		Timing:       common.RequireFromString("0.10"),
		Repeat:       common.RequireFromString("0.10"),
	}
}

// newOrchestratorForTest 组装检索推荐编排者；reader 为记忆读取端口替身
func newOrchestratorForTest(t *testing.T, query adapter.ProgramQueryClient, hotCities []string,
	reader memory.PreferenceReader) *search.Orchestrator {
	t.Helper()
	return search.NewOrchestrator(
		query,
		search.NewSignalLoader(nil, nil, 0),
		reader,
		nil,
		toolTestWeights(),
		func() time.Time { return toolTestNow },
		3,
		hotCities,
		20,
		50,
		3,
	)
}

// newToolForTest 组装检索工具，hotCities 为热门城市池配置
func newToolForTest(t *testing.T, query adapter.ProgramQueryClient, hotCities []string) *SearchProgramsTool {
	return NewSearchProgramsTool(newOrchestratorForTest(t, query, hotCities, nil))
}

// newToolWithMemoryForTest 组装带记忆读取端口的检索工具
func newToolWithMemoryForTest(t *testing.T, query adapter.ProgramQueryClient,
	reader memory.PreferenceReader) *SearchProgramsTool {
	t.Helper()
	return NewSearchProgramsTool(newOrchestratorForTest(t, query, nil, reader))
}

// toolTestCtx 注入会话上下文
func toolTestCtx() context.Context {
	return adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: "conv-1",
		UserId:         1001,
	})
}

// toolHit 构造可售节目，场次时间在注入时钟之后
func toolHit(programId int64, genres, artists []string) *vo.ProgramHit {
	price := common.RequireFromString("100.00")
	return &vo.ProgramHit{
		ProgramId:     programId,
		Name:          fmt.Sprintf("节目%d", programId),
		City:          "上海",
		Venue:         "上海大剧院",
		Genres:        genres,
		Artists:       artists,
		Listed:        true,
		MinPrice:      &price,
		SaleStartTime: toolTestNow.Add(-24 * time.Hour),
		Categories: []*vo.CategoryItem{{
			CategoryId: programId * 10, Name: "A档", Price: &price, Total: 10, Remain: 5, ShowTimeId: 100,
		}},
		ShowTimes: []*vo.ShowTimeBrief{{ShowTimeId: 100, ShowTime: toolTestNow.Add(9 * 24 * time.Hour)}},
	}
}

// toolSoldOutHit 构造售罄节目
func toolSoldOutHit(programId int64) *vo.ProgramHit {
	hit := toolHit(programId, []string{"话剧"}, nil)
	hit.Categories[0].Remain = 0
	return hit
}

// toolTestRespond 返回一条可售节目，供降级用例复用
func toolTestRespond(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil)}, nil
}

// TestSearchPrograms_TrimsInputWhitespace 验证模型入参各字符串字段在工具层去除首尾空白，领域侧收到规范值
func TestSearchPrograms_TrimsInputWhitespace(t *testing.T) {
	tests := []struct {
		name  string
		in    *SearchProgramsInput
		check func(t *testing.T, spec vo.WorkingMemorySpec)
	}{
		{
			name: "query",
			in:   &SearchProgramsInput{Query: "  演唱会  "},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if spec.Query != "演唱会" {
					t.Fatalf("query 应去除首尾空白: %q", spec.Query)
				}
			},
		},
		{
			name: "city",
			in:   &SearchProgramsInput{City: []string{"  上海  "}},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if len(spec.City) != 1 || spec.City[0] != "上海" {
					t.Fatalf("city 应去除首尾空白: %v", spec.City)
				}
			},
		},
		{
			name: "tags",
			in: &SearchProgramsInput{Tags: []TagInput{
				{Kind: enum.TagKindGenre, Value: "  悬疑剧  ", Polarity: enum.TagPolarityInclude},
			}},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if len(spec.Tags) != 1 || spec.Tags[0].Value != "悬疑剧" {
					t.Fatalf("标签取值应去除首尾空白: %+v", spec.Tags)
				}
			},
		},
		{
			name: "dateFrom",
			in:   &SearchProgramsInput{DateFrom: "  2026-07-04  "},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if spec.DateFrom != "2026-07-04 00:00:00" {
					t.Fatalf("dateFrom 应去除首尾空白后解析: %q", spec.DateFrom)
				}
			},
		},
		{
			name: "dateTo",
			in:   &SearchProgramsInput{DateTo: "  2026-07-05  "},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if spec.DateTo != "2026-07-05 23:59:59" {
					t.Fatalf("dateTo 应去除首尾空白后解析: %q", spec.DateTo)
				}
			},
		},
		{
			name: "priceMax",
			in:   &SearchProgramsInput{PriceMax: "  500  "},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if spec.PriceMax != "500" {
					t.Fatalf("priceMax 应去除首尾空白后解析: %q", spec.PriceMax)
				}
			},
		},
		{
			name: "unrestrictedKinds",
			in:   &SearchProgramsInput{UnrestrictedKinds: []string{"  genre  "}},
			check: func(t *testing.T, spec vo.WorkingMemorySpec) {
				if len(spec.UnrestrictedKinds) != 1 || spec.UnrestrictedKinds[0] != enum.TagKindGenre {
					t.Fatalf("unrestrictedKinds 应去除首尾空白: %+v", spec.UnrestrictedKinds)
				}
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query := &toolFakeQuery{respond: toolTestRespond}
			tool := newToolForTest(t, query, nil)
			out, err := tool.Invoke(toolTestCtx(), testCase.in)
			if err != nil {
				t.Fatalf("检索失败: %v", err)
			}
			wm := searchPayload(t, out).WorkingMemory
			if wm == nil {
				t.Fatalf("应产出工作记忆")
			}
			testCase.check(t, wm.Spec)
		})
	}
}

// TestSearchPrograms_NoAnchorStillSearches 验证无锚点不阻断检索并产出双视图
func TestSearchPrograms_NoAnchorStillSearches(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("无锚点不应返回错误: %v", err)
	}
	if len(query.queries) == 0 {
		t.Fatalf("无锚点仍必须发起检索")
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) == 0 || result.WorkingMemory == nil {
		t.Fatalf("应产出节目卡与生效规格: %+v", result)
	}
	if len(result.DroppedConstraints) != 0 {
		t.Fatalf("无锚点不应丢弃任何约束: %+v", result.DroppedConstraints)
	}
	for _, forbidden := range []string{"needClarify", "missingSlots", "askQuestions"} {
		if strings.Contains(out.ModelView, forbidden) {
			t.Fatalf("模型视图不应含澄清字段 %s: %s", forbidden, out.ModelView)
		}
	}
}

// TestSearchPrograms_PushdownPriceMax 验证预算上限随检索入参下推
func TestSearchPrograms_PushdownPriceMax(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool := newToolForTest(t, query, nil)

	if _, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{PriceMax: "500"}); err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) == 0 || query.queries[0].PriceMax == nil ||
		!query.queries[0].PriceMax.Equal(common.RequireFromString("500")) {
		t.Fatalf("预算上限应随检索下发，实际 %+v", query.queries)
	}
}

// TestSearchPrograms_RelaxationSteps 验证低于阈值先翻倍重查，仍不足再扩大并在达到阈值时停止
func TestSearchPrograms_RelaxationSteps(t *testing.T) {
	soldOutHit := func(programId int64) *vo.ProgramHit {
		hit := toolHit(programId, []string{"悬疑"}, nil)
		hit.Categories[0].Remain = 0
		return hit
	}
	query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if slices.Contains(q.Cities, "苏州") {
			return nil, nil
		}
		if len(q.IncludeTags) > 0 {
			return []*vo.ProgramHit{soldOutHit(1)}, nil
		}
		return []*vo.ProgramHit{toolHit(2, nil, nil), toolHit(3, nil, nil), toolHit(4, nil, nil)}, nil
	}}
	tool := newToolForTest(t, query, []string{"苏州"})

	in := &SearchProgramsInput{
		City: []string{"上海"},
		Tags: []TagInput{{Kind: enum.TagKindGenre, Value: "悬疑", Polarity: enum.TagPolarityInclude}},
	}
	out, err := tool.Invoke(toolTestCtx(), in)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 3 {
		t.Fatalf("扩大后应返回 3 张节目卡: %+v", result.ProgramCards)
	}
	if len(result.RankReasons) != len(result.ProgramCards) {
		t.Fatalf("排序解释应与节目卡同序: %d vs %d", len(result.RankReasons), len(result.ProgramCards))
	}
	relaxation := result.Relaxation
	if relaxation == nil || relaxation.Threshold != 3 || relaxation.Outcome != search.RelaxOutcomeMet {
		t.Fatalf("供给调节事实不符: %+v", relaxation)
	}
	if len(relaxation.Steps) != 1 || relaxation.Steps[0].Dim != "genre_preference" ||
		relaxation.Steps[0].Before != 0 || relaxation.Steps[0].After != 3 {
		t.Fatalf("应只记录达到阈值的类型供给调节步骤: %+v", relaxation.Steps)
	}
	if len(query.queries) != 3 {
		t.Fatalf("应为初始、翻倍与一次扩大共三次检索，实际 %d", len(query.queries))
	}
}

// TestSearchPrograms_ExcludeOnlyStillSearches 验证只有排除标签也发起检索
func TestSearchPrograms_ExcludeOnlyStillSearches(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool := newToolForTest(t, query, nil)

	in := &SearchProgramsInput{Tags: []TagInput{
		{Kind: enum.TagKindGenre, Value: "恐怖", Polarity: enum.TagPolarityExclude},
	}}
	if _, err := tool.Invoke(toolTestCtx(), in); err != nil {
		t.Fatalf("只有排除标签不应返回错误: %v", err)
	}
	if len(query.queries) == 0 {
		t.Fatalf("只有排除标签仍必须发起检索")
	}
}

// TestSearchPrograms_UnparseableTimeDegrades 验证时间解析失败丢弃约束、检索必达且双视图一致
func TestSearchPrograms_UnparseableTimeDegrades(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{DateFrom: "下下周末"})
	if err != nil {
		t.Fatalf("时间解析失败不应返回错误: %v", err)
	}
	if len(query.queries) == 0 {
		t.Fatalf("解析失败仍必须发起检索")
	}
	got := searchPayload(t, out).DroppedConstraints
	if len(got) != 1 || got[0] != enum.SlotTimePref {
		t.Fatalf("事件视图应含 time_pref: %+v", got)
	}
	if !strings.Contains(out.ModelView, "time_pref") {
		t.Fatalf("模型视图应含 time_pref: %s", out.ModelView)
	}
	result := searchPayload(t, out)
	if result.WorkingMemory == nil || result.WorkingMemory.Spec.DateFrom != "" || result.WorkingMemory.Spec.DateTo != "" {
		t.Fatalf("丢弃的时间窗不得进入生效规格: %+v", result.WorkingMemory)
	}
}

// TestSearchPrograms_DoublingRetry 验证空结果翻倍重查一次且不超过上限
func TestSearchPrograms_DoublingRetry(t *testing.T) {
	query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if q.PageSize == 40 {
			return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil)}, nil
		}
		return []*vo.ProgramHit{toolSoldOutHit(2), toolSoldOutHit(3)}, nil
	}}
	tool := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: []string{"上海"}})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) != 2 || query.queries[0].PageSize != 20 || query.queries[1].PageSize != 40 {
		t.Fatalf("应翻倍重查一次，实际入参 %+v", query.queries)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 1 || result.ProgramCards[0].ProgramId != 1 {
		t.Fatalf("重查命中未生效: %+v", result.ProgramCards)
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != search.RelaxOutcomeNoRelaxableDimension {
		t.Fatalf("翻倍后仍不足且无可用维度时应记录 no_relaxable_dimension: %+v", result.Relaxation)
	}
}

// TestSearchPrograms_BelowThresholdDoublesAndReturns 验证低于阈值先翻倍重查，无可用调节维度时按原结果返回
func TestSearchPrograms_BelowThresholdDoublesAndReturns(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil)}, nil
	}}
	tool := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: []string{"上海"}})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) != 2 || query.queries[0].PageSize != 20 || query.queries[1].PageSize != 40 {
		t.Fatalf("低于阈值应翻倍重查一次，实际入参 %+v", query.queries)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 2 {
		t.Fatalf("无可用调节维度时应返回原结果: %+v", result)
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != search.RelaxOutcomeNoRelaxableDimension ||
		len(result.Relaxation.Steps) != 0 {
		t.Fatalf("无可用调节维度时应记录 no_relaxable_dimension: %+v", result.Relaxation)
	}
}

// TestSearchPrograms_ViewSeparation 验证模型视图不含过滤明细与排序数值、事件侧保留计数与有界样本
func TestSearchPrograms_ViewSeparation(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		hits := make([]*vo.ProgramHit, 0, 35)
		for i := 1; i <= 30; i++ {
			hits = append(hits, toolSoldOutHit(int64(i)))
		}
		for i := 31; i <= 35; i++ {
			hits = append(hits, toolHit(int64(i), []string{"话剧"}, nil))
		}
		return hits, nil
	}}
	tool := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: []string{"上海"}})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 5 {
		t.Fatalf("事件侧应返回 5 张可见节目卡，实际 %d 条", len(result.ProgramCards))
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != search.RelaxOutcomeMet ||
		result.Relaxation.Threshold != 3 || len(result.Relaxation.Steps) != 0 {
		t.Fatalf("初始达标应记录 met 与空步骤: %+v", result.Relaxation)
	}
	if len(result.RankReasons) != len(result.ProgramCards) {
		t.Fatalf("事件侧排序解释应与节目卡同序: %d vs %d", len(result.RankReasons), len(result.ProgramCards))
	}
	if data, err := json.Marshal(result); err != nil {
		t.Fatalf("事件载荷序列化失败: %v", err)
	} else if strings.Contains(string(data), "filteredOut") {
		t.Fatalf("事件载荷不应包含过滤明细: %s", data)
	}
	var view struct {
		ProgramCards       []*vo.ModelProgramCard `json:"programCards"`
		Relaxation         *vo.Relaxation         `json:"relaxation"`
		DroppedConstraints []enum.Slot            `json:"droppedConstraints"`
	}
	if err := json.Unmarshal([]byte(out.ModelView), &view); err != nil {
		t.Fatalf("模型视图反序列化失败: %v", err)
	}
	if len(view.ProgramCards) != 5 {
		t.Fatalf("模型视图应含 5 张节目卡: %s", out.ModelView)
	}
	if view.Relaxation == nil || view.Relaxation.Outcome != search.RelaxOutcomeMet || len(view.Relaxation.Steps) != 0 {
		t.Fatalf("模型视图应携带与事件同源的供给调节事实: %s", out.ModelView)
	}
	for i, card := range view.ProgramCards {
		shared := result.ProgramCards[i]
		if card.ProgramId != shared.ProgramId || card.Title != shared.Title || card.City != shared.City ||
			card.Venue != shared.Venue || card.ShowTime != shared.ShowTime || card.HasRemain != shared.HasRemain {
			t.Fatalf("第 %d 张模型卡与事件卡共享字段不一致: %+v vs %+v", i, card, shared)
		}
	}
	for _, forbidden := range []string{"filteredOut", "workingMemory", "rankReasons", "score", "availability", "recommendReasons"} {
		if strings.Contains(out.ModelView, forbidden) {
			t.Fatalf("模型视图不应包含 %s", forbidden)
		}
	}
}

// TestBuildOutput_DualViews 断言同一批命中投影出双视图：模型卡内联标签与艺人，事件卡保留导航字段且不含模型字段
func TestBuildOutput_DualViews(t *testing.T) {
	one := common.NewFromInt(1)
	tests := []struct {
		name        string
		hit         *vo.ProgramHit
		reason      *vo.RankReason
		wantSignals []enum.RecommendSignal
		wantArtists []string
		wantGenres  []string
	}{
		{
			name:   "四路信号命中且艺人非空",
			hit:    toolHit(1, []string{"话剧"}, []string{"周深"}),
			reason: &vo.RankReason{ProgramId: 1, Relevance: one, Favorite: one, History: one, Preference: one},
			wantSignals: []enum.RecommendSignal{
				enum.RecommendSignalRelevance, enum.RecommendSignalFavorite,
				enum.RecommendSignalHistory, enum.RecommendSignalPreference,
			},
			wantArtists: []string{"周深"},
			wantGenres:  []string{"话剧"},
		},
		{
			name:        "无偏好证据且无艺人",
			hit:         toolHit(2, nil, nil),
			reason:      &vo.RankReason{ProgramId: 2, Availability: one},
			wantSignals: []enum.RecommendSignal{},
			wantArtists: []string{},
			wantGenres:  []string{},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			out, err := buildOutput(&search.SearchOutput{
				Hits:               []*vo.ProgramHit{testCase.hit},
				RankReasons:        []*vo.RankReason{testCase.reason},
				Relaxation:         &vo.Relaxation{Steps: []*vo.RelaxStep{}},
				DroppedConstraints: []enum.Slot{},
			}, nil, false)
			if err != nil {
				t.Fatalf("构造双视图失败: %v", err)
			}
			event := searchPayload(t, out)
			if len(event.ProgramCards) != 1 || len(event.RankReasons) != 1 {
				t.Fatalf("事件视图应含 1 张节目卡与 1 条排序解释: %+v", event)
			}
			eventCard := event.ProgramCards[0]
			wantDeepLink := fmt.Sprintf("/programs/%d", eventCard.ProgramId)
			if eventCard.DeepLink != wantDeepLink {
				t.Fatalf("事件卡深链应为 %s，实际 %s", wantDeepLink, eventCard.DeepLink)
			}
			eventJSON, err := json.Marshal(eventCard)
			if err != nil {
				t.Fatalf("序列化事件卡失败: %v", err)
			}
			for _, forbidden := range []string{"artists", "recommendSignals"} {
				if strings.Contains(string(eventJSON), forbidden) {
					t.Fatalf("事件卡不应包含模型字段 %s: %s", forbidden, eventJSON)
				}
			}
			// 事件卡键集合：共用事实 + 导航参数，共 12 个键
			eventFields := map[string]json.RawMessage{}
			if err := json.Unmarshal(eventJSON, &eventFields); err != nil {
				t.Fatalf("事件卡键集合解析失败: %v", err)
			}
			wantKeys := []string{"programId", "title", "description", "genres", "city", "venue", "showTime",
				"minPrice", "maxPrice", "hasRemain", "imageUrl", "deepLink"}
			if len(eventFields) != len(wantKeys) {
				t.Fatalf("事件卡键数量应为 %d，实际 %d: %s", len(wantKeys), len(eventFields), eventJSON)
			}
			for _, key := range wantKeys {
				if _, ok := eventFields[key]; !ok {
					t.Fatalf("事件卡缺少键 %s: %s", key, eventJSON)
				}
			}

			var view struct {
				ProgramCards []*vo.ModelProgramCard `json:"programCards"`
			}
			if err := json.Unmarshal([]byte(out.ModelView), &view); err != nil {
				t.Fatalf("模型视图反序列化失败: %v", err)
			}
			if len(view.ProgramCards) != 1 {
				t.Fatalf("模型视图应含 1 张节目卡: %s", out.ModelView)
			}
			modelCard := view.ProgramCards[0]
			if modelCard.ProgramId != eventCard.ProgramId || modelCard.Title != eventCard.Title ||
				modelCard.Description != eventCard.Description || modelCard.City != eventCard.City ||
				modelCard.Venue != eventCard.Venue || modelCard.ShowTime != eventCard.ShowTime ||
				modelCard.HasRemain != eventCard.HasRemain {
				t.Fatalf("两视图共享字段取值不一致: %+v vs %+v", modelCard, eventCard)
			}
			if !slices.Equal(modelCard.Artists, testCase.wantArtists) {
				t.Fatalf("模型卡艺人取值不符: got %v want %v", modelCard.Artists, testCase.wantArtists)
			}
			if !slices.Equal(modelCard.Genres, testCase.wantGenres) || !slices.Equal(eventCard.Genres, testCase.wantGenres) {
				t.Fatalf("两张卡的 genres 应同源且为空数组: model=%v event=%v want=%v",
					modelCard.Genres, eventCard.Genres, testCase.wantGenres)
			}
			if modelCard.RecommendSignals == nil || !slices.Equal(modelCard.RecommendSignals, testCase.wantSignals) {
				t.Fatalf("模型卡推荐理由标签不符: got %v want %v", modelCard.RecommendSignals, testCase.wantSignals)
			}
			for _, forbidden := range []string{"categoryId", "deepLink", "recommendReasons"} {
				if strings.Contains(out.ModelView, forbidden) {
					t.Fatalf("模型视图不应包含 %s: %s", forbidden, out.ModelView)
				}
			}
		})
	}
}

// TestSearchPrograms_SimilarRecommend 验证相似推荐排除当前节目、同艺人优先再补同类型并截断到内部上限
func TestSearchPrograms_SimilarRecommend(t *testing.T) {
	query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		for _, tag := range q.IncludeTags {
			if tag.Kind == enum.TagKindArtist {
				return []*vo.ProgramHit{
					toolHit(101, []string{"话剧"}, []string{"周深"}),
					toolHit(201, []string{"话剧"}, []string{"周深"}),
					toolHit(202, []string{"话剧"}, []string{"周深"}),
				}, nil
			}
		}
		return []*vo.ProgramHit{
			toolHit(201, []string{"话剧"}, []string{"周深"}),
			toolHit(301, []string{"话剧"}, nil),
			toolHit(302, []string{"话剧"}, nil),
		}, nil
	}}
	tool := newToolForTest(t, query, nil)

	in := &SearchProgramsInput{
		City: []string{"上海"},
		Tags: []TagInput{
			{Kind: enum.TagKindArtist, Value: "周深", Polarity: enum.TagPolarityInclude},
			{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude},
		},
		Mode:              search.ModeSimilar,
		ExcludeProgramIds: []int64{101},
	}
	out, err := tool.Invoke(toolTestCtx(), in)
	if err != nil {
		t.Fatalf("相似推荐失败: %v", err)
	}
	result := searchPayload(t, out)
	got := make([]int64, 0, len(result.ProgramCards))
	for _, card := range result.ProgramCards {
		got = append(got, card.ProgramId)
	}
	want := []int64{201, 202, 301, 302}
	if len(got) != len(want) {
		t.Fatalf("相似推荐返回条数应不超过统一条数上限（本轮 4 条均未超上限），实际 %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("相似推荐顺序不符: got %v want %v", got, want)
		}
	}
	if len(query.queries) != 2 {
		t.Fatalf("应先同艺人再同类型共两次检索，实际 %d", len(query.queries))
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != search.RelaxOutcomeMet ||
		len(result.Relaxation.Steps) != 0 {
		t.Fatalf("相似推荐不参与阈值调节，供给调节步骤应为空数组: %+v", result.Relaxation)
	}
	second := query.queries[1]
	if len(second.IncludeTags) != 1 || second.IncludeTags[0].Kind != enum.TagKindGenre {
		t.Fatalf("第二次检索应只带类型标签: %+v", second.IncludeTags)
	}
	if !slices.Equal(query.queries[0].ExcludeProgramIds, []int64{101}) {
		t.Fatalf("同艺人阶段应把当前节目下推排除: %v", query.queries[0].ExcludeProgramIds)
	}
	if !slices.Equal(second.ExcludeProgramIds, []int64{101, 201, 202}) {
		t.Fatalf("同类型补足阶段应把已选节目并入排除集: %v", second.ExcludeProgramIds)
	}
}

// TestSearchPrograms_RebatchUsesNormalFlowAndExcludesEveryStage 验证换一批走普通检索：排除在初始、翻倍与供给调节每步生效，并可经扩大达到阈值
func TestSearchPrograms_RebatchUsesNormalFlowAndExcludesEveryStage(t *testing.T) {
	query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if slices.Contains(q.Cities, "苏州") {
			return []*vo.ProgramHit{
				toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil),
				toolHit(3, []string{"话剧"}, nil), toolHit(4, []string{"话剧"}, nil),
				toolHit(5, []string{"话剧"}, nil),
			}, nil
		}
		if len(q.IncludeTags) == 0 {
			return []*vo.ProgramHit{
				toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil),
				toolHit(3, []string{"话剧"}, nil), toolHit(4, []string{"话剧"}, nil),
			}, nil
		}
		return []*vo.ProgramHit{
			toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil),
			toolHit(9, []string{"话剧"}, nil),
		}, nil
	}}
	tool := newToolForTest(t, query, []string{"苏州"})

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{
		City:              []string{"上海"},
		Tags:              []TagInput{{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude}},
		ExcludeProgramIds: []int64{1, 2},
	})
	if err != nil {
		t.Fatalf("换一批检索失败: %v", err)
	}
	result := searchPayload(t, out)
	got := make([]int64, 0, len(result.ProgramCards))
	for _, card := range result.ProgramCards {
		got = append(got, card.ProgramId)
	}
	if want := []int64{3, 4, 5}; !slices.Equal(got, want) {
		t.Fatalf("换一批应走普通供给调节流程并全程排除已展示节目: got %v want %v", got, want)
	}
	if result.Relaxation == nil || result.Relaxation.Threshold != 3 ||
		result.Relaxation.Outcome != search.RelaxOutcomeMet {
		t.Fatalf("供给调节阈值与结果状态不符: %+v", result.Relaxation)
	}
	wantDims := []string{"genre_preference", "hot_cities"}
	if len(result.Relaxation.Steps) != len(wantDims) {
		t.Fatalf("供给调节步骤不符: %+v", result.Relaxation.Steps)
	}
	for i, dim := range wantDims {
		if result.Relaxation.Steps[i].Dim != dim {
			t.Fatalf("第 %d 步调节维度应为 %s: %+v", i+1, dim, result.Relaxation.Steps)
		}
	}
	wantPages := []int{22, 44, 22, 22}
	if len(query.queries) != len(wantPages) {
		t.Fatalf("检索次数不符: got %d want %d", len(query.queries), len(wantPages))
	}
	for i, page := range wantPages {
		if query.queries[i].PageSize != page {
			t.Fatalf("第 %d 次检索条数应为 %d，实际 %d", i+1, page, query.queries[i].PageSize)
		}
		if !slices.Equal(query.queries[i].ExcludeProgramIds, []int64{1, 2}) {
			t.Fatalf("第 %d 次检索应全程下推排除 ID: %v", i+1, query.queries[i].ExcludeProgramIds)
		}
	}
}

// TestSearchPrograms_ModeDefaultsAndThreshold 验证内部条数限制：两条路径统一 20 条、排除扩页与非法 mode 回退普通检索
func TestSearchPrograms_ModeDefaultsAndThreshold(t *testing.T) {
	hitsByPageSize := func(q *vo.ProgramQuery) []*vo.ProgramHit {
		hits := make([]*vo.ProgramHit, 0, q.PageSize)
		for i := 0; i < q.PageSize; i++ {
			hits = append(hits, toolHit(int64(i+1), []string{"话剧"}, nil))
		}
		return hits
	}
	twoHits := func(_ *vo.ProgramQuery) []*vo.ProgramHit {
		return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil)}
	}
	tests := []struct {
		name          string
		input         *SearchProgramsInput
		respond       func(*vo.ProgramQuery) []*vo.ProgramHit
		wantCards     int
		wantPages     []int
		wantThreshold int
		wantOutcome   string
	}{
		{
			name:          "普通检索固定返回 20 条",
			input:         &SearchProgramsInput{},
			respond:       hitsByPageSize,
			wantCards:     20,
			wantPages:     []int{20},
			wantThreshold: 3,
			wantOutcome:   search.RelaxOutcomeMet,
		},
		{
			name:          "相似推荐按统一条数上限截断并下推去重排除 ID 扩页",
			input:         &SearchProgramsInput{Mode: search.ModeSimilar, ExcludeProgramIds: []int64{1, 1, 2}},
			respond:       hitsByPageSize,
			wantCards:     20,
			wantPages:     []int{22},
			wantThreshold: 0,
			wantOutcome:   search.RelaxOutcomeMet,
		},
		{
			name:          "非法 mode 按普通检索处理",
			input:         &SearchProgramsInput{Mode: "unknown"},
			respond:       twoHits,
			wantCards:     2,
			wantPages:     []int{20, 40},
			wantThreshold: 3,
			wantOutcome:   search.RelaxOutcomeNoRelaxableDimension,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
				return tt.respond(q), nil
			}}
			out, err := newToolForTest(t, query, nil).Invoke(toolTestCtx(), tt.input)
			if err != nil {
				t.Fatalf("检索失败: %v", err)
			}
			result := searchPayload(t, out)
			if got := len(result.ProgramCards); got != tt.wantCards {
				t.Fatalf("返回条数不符: got %d want %d", got, tt.wantCards)
			}
			if len(query.queries) != len(tt.wantPages) {
				t.Fatalf("检索次数不符: got %d want %d", len(query.queries), len(tt.wantPages))
			}
			wantExclude := utils.Distinct(tt.input.ExcludeProgramIds)
			for i, page := range tt.wantPages {
				if query.queries[i].PageSize != page {
					t.Fatalf("第 %d 次检索条数应为 %d，实际 %d", i+1, page, query.queries[i].PageSize)
				}
				if !slices.Equal(query.queries[i].ExcludeProgramIds, wantExclude) {
					t.Fatalf("第 %d 次检索排除 ID 不符: got %v want %v", i+1, query.queries[i].ExcludeProgramIds, wantExclude)
				}
			}
			if result.Relaxation == nil || result.Relaxation.Threshold != tt.wantThreshold ||
				result.Relaxation.Outcome != tt.wantOutcome {
				t.Fatalf("阈值或结果状态不符: %+v", result.Relaxation)
			}
			excluded := make(map[int64]bool, len(tt.input.ExcludeProgramIds))
			for _, id := range tt.input.ExcludeProgramIds {
				excluded[id] = true
			}
			for _, card := range result.ProgramCards {
				if excluded[card.ProgramId] {
					t.Fatalf("结果不应包含排除节目 %d: %+v", card.ProgramId, result.ProgramCards)
				}
			}
		})
	}
}

// TestSearchPrograms_MultipleCities 验证城市多值：去空白、去空、去重、封顶 8，一次下推检索，工作记忆保留原话数组
func TestSearchPrograms_MultipleCities(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{
			toolHit(2, []string{"话剧"}, nil),
			toolHit(3, []string{"话剧"}, nil),
			toolHit(4, []string{"话剧"}, nil),
		}, nil
	}}
	tool := newToolForTest(t, query, nil)
	in := &SearchProgramsInput{City: []string{
		"  上海  ", "北京", "上海", "  ", "苏州", "南京", "杭州", "成都", "武汉", "广州",
	}}
	out, err := tool.Invoke(toolTestCtx(), in)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	wm := searchPayload(t, out).WorkingMemory
	if wm == nil {
		t.Fatalf("应产出工作记忆")
	}
	want := []string{"上海", "北京", "苏州", "南京", "杭州", "成都", "武汉", "广州"}
	if !slices.Equal(wm.Spec.City, want) {
		t.Fatalf("城市应清洗并封顶 8 个: got %v want %v", wm.Spec.City, want)
	}
	if len(query.queries) != 1 || !slices.Equal(query.queries[0].Cities, want) {
		t.Fatalf("多城应一次下推检索: %+v", query.queries)
	}
}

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
		steps      []step
		wantEvents [][]int64
		wantCity   []string
	}{
		{
			name: "单轮多次调用并集去重",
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
			name: "会话仅保序去重不截断",
			initial: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101, 102},
			},
			steps: []step{
				{input: &SearchProgramsInput{City: []string{"上海"}}, ids: []int64{102, 103, 104}},
			},
			wantEvents: [][]int64{{101, 102, 103, 104}},
			wantCity:   []string{"上海"},
		},
		{
			name: "相似推荐只累计展示 ID 不改持久化条件",
			initial: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101},
			},
			steps: []step{
				{input: &SearchProgramsInput{City: []string{"北京"}, Mode: search.ModeSimilar, ExcludeProgramIds: []int64{101}}, ids: []int64{201, 202, 203}, city: "北京"},
			},
			wantEvents: [][]int64{{101, 201, 202, 203}},
			wantCity:   []string{"上海"},
		},
		{
			name: "换一批走普通检索更新持久化条件",
			initial: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101},
			},
			steps: []step{
				{input: &SearchProgramsInput{City: []string{"北京"}, ExcludeProgramIds: []int64{101}}, ids: []int64{201, 202, 203}, city: "北京"},
			},
			wantEvents: [][]int64{{101, 201, 202, 203}},
			wantCity:   []string{"北京"},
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
			session := adapter.NewWorkingMemorySession(c.initial)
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
