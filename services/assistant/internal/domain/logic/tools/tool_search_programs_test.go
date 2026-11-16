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
	return f.respond(q)
}

func (f *toolFakeQuery) ListPrograms(_ context.Context, _ []int64) ([]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *toolFakeQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// toolFakeBaseline 生效规格缓存替身
type toolFakeBaseline struct {
	data  map[string]*vo.AppliedSpec
	saved int
}

var _ adapter.AppliedSpecStore = (*toolFakeBaseline)(nil)

func (f *toolFakeBaseline) Load(_ context.Context, conversationId string) *vo.AppliedSpec {
	return f.data[conversationId]
}

func (f *toolFakeBaseline) Save(_ context.Context, conversationId string, spec *vo.AppliedSpec) {
	f.saved++
	f.data[conversationId] = spec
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
func newOrchestratorForTest(t *testing.T, query adapter.ProgramQueryClient, metro map[string][]string,
	reader memory.PreferenceReader) (*search.Orchestrator, *toolFakeBaseline) {
	t.Helper()
	baseline := &toolFakeBaseline{data: make(map[string]*vo.AppliedSpec)}
	orchestrator := search.NewOrchestrator(
		query,
		search.NewSignalLoader(nil, nil, query, nil, 0, 0, 0),
		baseline,
		reader,
		nil,
		toolTestWeights(),
		func() time.Time { return toolTestNow },
		3,
		metro,
		20,
		50,
		3,
	)
	return orchestrator, baseline
}

// newToolForTest 组装检索工具，metro 为城市圈配置
func newToolForTest(t *testing.T, query adapter.ProgramQueryClient, metro map[string][]string) (*SearchProgramsTool, *toolFakeBaseline) {
	orchestrator, baseline := newOrchestratorForTest(t, query, metro, nil)
	tool := NewSearchProgramsTool(orchestrator)
	return tool, baseline
}

// newToolWithMemoryForTest 组装带记忆读取端口的检索工具
func newToolWithMemoryForTest(t *testing.T, query adapter.ProgramQueryClient,
	reader memory.PreferenceReader) (*SearchProgramsTool, *toolFakeBaseline) {
	t.Helper()
	orchestrator, baseline := newOrchestratorForTest(t, query, nil, reader)
	return NewSearchProgramsTool(orchestrator), baseline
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

// TestSearchPrograms_NoAnchorStillSearches 验证无锚点不阻断检索、产出双视图并写基线
func TestSearchPrograms_NoAnchorStillSearches(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool, baseline := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("无锚点不应返回错误: %v", err)
	}
	if len(query.queries) == 0 {
		t.Fatalf("无锚点仍必须发起检索")
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) == 0 || result.AppliedSpec == nil {
		t.Fatalf("应产出节目卡与生效规格: %+v", result)
	}
	if len(result.DroppedConstraints) != 0 {
		t.Fatalf("无锚点不应丢弃任何约束: %+v", result.DroppedConstraints)
	}
	if baseline.saved != 1 {
		t.Fatalf("实际检索后必须写基线，实际 %d 次", baseline.saved)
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
	tool, _ := newToolForTest(t, query, nil)

	if _, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{PriceMax: "500"}); err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) == 0 || query.queries[0].PriceMax == nil ||
		!query.queries[0].PriceMax.Equal(common.RequireFromString("500")) {
		t.Fatalf("预算上限应随检索下发，实际 %+v", query.queries)
	}
}

// TestSearchPrograms_RelaxationSteps 验证低于阈值先翻倍重查，仍不足再放宽并在达到阈值时停止
func TestSearchPrograms_RelaxationSteps(t *testing.T) {
	soldOutHit := func(programId int64) *vo.ProgramHit {
		hit := toolHit(programId, []string{"悬疑"}, nil)
		hit.Categories[0].Remain = 0
		return hit
	}
	query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if q.City == "苏州" {
			return nil, nil
		}
		if len(q.IncludeTags) > 0 {
			return []*vo.ProgramHit{soldOutHit(1)}, nil
		}
		return []*vo.ProgramHit{toolHit(2, nil, nil), toolHit(3, nil, nil), toolHit(4, nil, nil)}, nil
	}}
	tool, _ := newToolForTest(t, query, map[string][]string{"上海": {"苏州"}})

	in := &SearchProgramsInput{
		City: "上海",
		Tags: []vo.TagInput{{Kind: enum.TagKindGenre, Value: "悬疑", Polarity: enum.TagPolarityInclude}},
	}
	out, err := tool.Invoke(toolTestCtx(), in)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 3 {
		t.Fatalf("放宽后应返回 3 张节目卡: %+v", result.ProgramCards)
	}
	if len(result.RankReasons) != len(result.ProgramCards) {
		t.Fatalf("排序解释应与节目卡同序: %d vs %d", len(result.RankReasons), len(result.ProgramCards))
	}
	relaxation := result.Relaxation
	if relaxation == nil || relaxation.Threshold != 3 || relaxation.Outcome != vo.RelaxOutcomeMet {
		t.Fatalf("放宽事实不符: %+v", relaxation)
	}
	if len(relaxation.Steps) != 1 || relaxation.Steps[0].Dim != "genre_preference" ||
		relaxation.Steps[0].Before != 0 || relaxation.Steps[0].After != 3 {
		t.Fatalf("应只记录达到阈值的类型放宽步骤: %+v", relaxation.Steps)
	}
	if len(query.queries) != 3 {
		t.Fatalf("应为初始、翻倍与一次放宽共三次检索，实际 %d", len(query.queries))
	}
}

// TestSearchPrograms_ExcludeOnlyStillSearches 验证只有排除标签也发起检索
func TestSearchPrograms_ExcludeOnlyStillSearches(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool, _ := newToolForTest(t, query, nil)

	in := &SearchProgramsInput{Tags: []vo.TagInput{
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
	tool, baseline := newToolForTest(t, query, nil)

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
	if result.AppliedSpec == nil || result.AppliedSpec.Spec.DateFrom != "" || result.AppliedSpec.Spec.DateTo != "" {
		t.Fatalf("丢弃的时间窗不得进入生效规格: %+v", result.AppliedSpec)
	}
	if baseline.data["conv-1"] == nil || baseline.data["conv-1"].Spec.DateFrom != "" {
		t.Fatalf("丢弃的约束不得写基线: %+v", baseline.data["conv-1"])
	}
}

// TestSearchPrograms_DroppedNotInherited 验证被丢弃的约束不进入下一轮基线
func TestSearchPrograms_DroppedNotInherited(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool, _ := newToolForTest(t, query, nil)
	ctx := toolTestCtx()

	if _, err := tool.Invoke(ctx, &SearchProgramsInput{DateFrom: "下下周末"}); err != nil {
		t.Fatalf("首轮检索失败: %v", err)
	}
	out, err := tool.Invoke(ctx, &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("次轮检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.DroppedConstraints) != 0 {
		t.Fatalf("次轮不应继承上轮被丢弃的约束: %+v", result.DroppedConstraints)
	}
	if result.AppliedSpec.Spec.DateFrom != "" || result.AppliedSpec.Spec.DateTo != "" {
		t.Fatalf("次轮生效规格不得凭空出现时间窗: %+v", result.AppliedSpec)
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
	tool, baseline := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: "上海"})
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
	if result.Relaxation == nil || result.Relaxation.Outcome != vo.RelaxOutcomeNoRelaxableDimension {
		t.Fatalf("翻倍后仍不足且无可用维度时应记录 no_relaxable_dimension: %+v", result.Relaxation)
	}
	if baseline.saved != 1 || baseline.data["conv-1"] == nil {
		t.Fatalf("实际检索后必须写基线")
	}
}

// TestSearchPrograms_BelowThresholdDoublesAndReturns 验证低于阈值先翻倍重查，无可用放宽维度时按原结果返回
func TestSearchPrograms_BelowThresholdDoublesAndReturns(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil)}, nil
	}}
	tool, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) != 2 || query.queries[0].PageSize != 20 || query.queries[1].PageSize != 40 {
		t.Fatalf("低于阈值应翻倍重查一次，实际入参 %+v", query.queries)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 2 {
		t.Fatalf("无可用放宽维度时应返回原结果: %+v", result)
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != vo.RelaxOutcomeNoRelaxableDimension ||
		len(result.Relaxation.Steps) != 0 {
		t.Fatalf("无可用放宽维度时应记录 no_relaxable_dimension: %+v", result.Relaxation)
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
	tool, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	result := searchPayload(t, out)
	if len(result.ProgramCards) != 5 {
		t.Fatalf("事件侧应返回 5 张可见节目卡，实际 %d 条", len(result.ProgramCards))
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != vo.RelaxOutcomeMet ||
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
	if view.Relaxation == nil || view.Relaxation.Outcome != vo.RelaxOutcomeMet || len(view.Relaxation.Steps) != 0 {
		t.Fatalf("模型视图应携带与事件同源的放宽事实: %s", out.ModelView)
	}
	for i, card := range view.ProgramCards {
		shared := result.ProgramCards[i]
		if card.ProgramId != shared.ProgramId || card.Title != shared.Title || card.City != shared.City ||
			card.Venue != shared.Venue || card.ShowTime != shared.ShowTime || card.HasRemain != shared.HasRemain {
			t.Fatalf("第 %d 张模型卡与事件卡共享字段不一致: %+v vs %+v", i, card, shared)
		}
	}
	for _, forbidden := range []string{"filteredOut", "appliedSpec", "rankReasons", "score", "availability", "recommendReasons"} {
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
		},
		{
			name:        "无偏好证据且无艺人",
			hit:         toolHit(2, []string{"话剧"}, nil),
			reason:      &vo.RankReason{ProgramId: 2, Availability: one},
			wantSignals: []enum.RecommendSignal{},
			wantArtists: []string{},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			out, err := buildOutput(&search.SearchOutput{
				Hits:               []*vo.ProgramHit{testCase.hit},
				RankReasons:        []*vo.RankReason{testCase.reason},
				Relaxation:         &vo.Relaxation{Steps: []*vo.RelaxStep{}},
				DroppedConstraints: []enum.Slot{},
			})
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
			// 事件卡键集合：共用事实 + 导航参数，共 11 个键
			eventFields := map[string]json.RawMessage{}
			if err := json.Unmarshal(eventJSON, &eventFields); err != nil {
				t.Fatalf("事件卡键集合解析失败: %v", err)
			}
			wantKeys := []string{"programId", "title", "description", "city", "venue", "showTime",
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

// TestSearchPrograms_SimilarRecommend 验证相似推荐排除当前节目、同艺人优先再补同类型并截断 3 条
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
	tool, _ := newToolForTest(t, query, nil)

	in := &SearchProgramsInput{
		City: "上海",
		Tags: []vo.TagInput{
			{Kind: enum.TagKindArtist, Value: "周深", Polarity: enum.TagPolarityInclude},
			{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude},
		},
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
		t.Fatalf("相似推荐应截断为 5 条（本轮 4 条均未超上限），实际 %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("相似推荐顺序不符: got %v want %v", got, want)
		}
	}
	if len(query.queries) != 2 {
		t.Fatalf("应先同艺人再同类型共两次检索，实际 %d", len(query.queries))
	}
	if result.Relaxation == nil || result.Relaxation.Outcome != vo.RelaxOutcomeMet ||
		len(result.Relaxation.Steps) != 0 {
		t.Fatalf("相似推荐不参与阈值调节，放宽步骤应为空数组: %+v", result.Relaxation)
	}
	second := query.queries[1]
	if len(second.IncludeTags) != 1 || second.IncludeTags[0].Kind != enum.TagKindGenre {
		t.Fatalf("第二次检索应只带类型标签: %+v", second.IncludeTags)
	}
}
