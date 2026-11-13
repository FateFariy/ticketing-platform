package tools

import (
	"context"
	"fmt"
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

// toolProbeQuery 归一校验替身：任何试查都命中
type toolProbeQuery struct{ calls int }

var _ adapter.ProgramQueryClient = (*toolProbeQuery)(nil)

func (f *toolProbeQuery) SearchPrograms(_ context.Context, _ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.calls++
	return []*vo.ProgramHit{{ProgramId: 1}}, nil
}

func (f *toolProbeQuery) ListPrograms(_ context.Context, _ []int64) ([]*vo.ProgramHit, error) {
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

// newManagerForTest 组装检索推荐管理器；reader 为记忆读取端口替身
func newManagerForTest(t *testing.T, query adapter.ProgramQueryClient, metro []string,
	reader memory.PreferenceReader) (*search.Manager, *toolFakeBaseline, *toolProbeQuery) {
	t.Helper()
	baseline := &toolFakeBaseline{data: make(map[string]*vo.AppliedSpec)}
	probe := &toolProbeQuery{}
	manager := search.NewManager(&search.ManagerDeps{
		Query:          query,
		Probe:          probe,
		Signals:        search.NewSignalLoader(&search.SignalLoaderDeps{Programs: query}),
		Baselines:      baseline,
		Memory:         reader,
		Weights:        toolTestWeights(),
		DateWidenDays:  3,
		MetroCities:    metro,
		SearchLimit:    20,
		SearchMaxLimit: 50,
		Now:            func() time.Time { return toolTestNow },
	})
	return manager, baseline, probe
}

// newToolForTest 组装检索工具，metro 为城市圈配置
func newToolForTest(t *testing.T, query adapter.ProgramQueryClient, metro []string) (*SearchProgramsTool, *toolFakeBaseline, *toolProbeQuery) {
	manager, baseline, probe := newManagerForTest(t, query, metro, nil)
	tool := NewSearchProgramsTool(&SearchProgramsToolDeps{Search: manager})
	return tool, baseline, probe
}

// newToolWithMemoryForTest 组装带记忆读取端口的检索工具
func newToolWithMemoryForTest(t *testing.T, query adapter.ProgramQueryClient,
	reader memory.PreferenceReader) (*SearchProgramsTool, *toolFakeBaseline) {
	t.Helper()
	manager, baseline, _ := newManagerForTest(t, query, nil, reader)
	return NewSearchProgramsTool(&SearchProgramsToolDeps{Search: manager}), baseline
}

// toolTestCtx 注入会话上下文
func toolTestCtx() context.Context {
	return adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: "conv-1",
		UserId:         "u-1",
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
	tool, baseline, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{})
	if err != nil {
		t.Fatalf("无锚点不应返回错误: %v", err)
	}
	if len(query.queries) == 0 {
		t.Fatalf("无锚点仍必须发起检索")
	}
	if len(out.Result.ProgramCards) == 0 || out.Result.AppliedSpec == nil {
		t.Fatalf("应产出节目卡与生效规格: %+v", out.Result)
	}
	if len(out.Result.DroppedConstraints) != 0 {
		t.Fatalf("无锚点不应丢弃任何约束: %+v", out.Result.DroppedConstraints)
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

// TestSearchPrograms_ExcludeOnlyStillSearches 验证只有排除标签也发起检索
func TestSearchPrograms_ExcludeOnlyStillSearches(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool, _, _ := newToolForTest(t, query, nil)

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
	tool, baseline, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{DateFrom: "下下周末"})
	if err != nil {
		t.Fatalf("时间解析失败不应返回错误: %v", err)
	}
	if len(query.queries) == 0 {
		t.Fatalf("解析失败仍必须发起检索")
	}
	got := out.Result.DroppedConstraints
	if len(got) != 1 || got[0] != enum.SlotTimePref {
		t.Fatalf("事件视图应含 time_pref: %+v", got)
	}
	if !strings.Contains(out.ModelView, "time_pref") {
		t.Fatalf("模型视图应含 time_pref: %s", out.ModelView)
	}
	if out.Result.AppliedSpec == nil || out.Result.AppliedSpec.Spec.DateFrom != "" || out.Result.AppliedSpec.Spec.DateTo != "" {
		t.Fatalf("丢弃的时间窗不得进入生效规格: %+v", out.Result.AppliedSpec)
	}
	if baseline.data["conv-1"] == nil || baseline.data["conv-1"].Spec.DateFrom != "" {
		t.Fatalf("丢弃的约束不得写基线: %+v", baseline.data["conv-1"])
	}
}

// TestSearchPrograms_DroppedNotInherited 验证被丢弃的约束不进入下一轮基线
func TestSearchPrograms_DroppedNotInherited(t *testing.T) {
	query := &toolFakeQuery{respond: toolTestRespond}
	tool, _, _ := newToolForTest(t, query, nil)
	ctx := toolTestCtx()

	if _, err := tool.Invoke(ctx, &SearchProgramsInput{DateFrom: "下下周末"}); err != nil {
		t.Fatalf("首轮检索失败: %v", err)
	}
	out, err := tool.Invoke(ctx, &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("次轮检索失败: %v", err)
	}
	if len(out.Result.DroppedConstraints) != 0 {
		t.Fatalf("次轮不应继承上轮被丢弃的约束: %+v", out.Result.DroppedConstraints)
	}
	if out.Result.AppliedSpec.Spec.DateFrom != "" || out.Result.AppliedSpec.Spec.DateTo != "" {
		t.Fatalf("次轮生效规格不得凭空出现时间窗: %+v", out.Result.AppliedSpec)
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
	tool, baseline, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) != 2 || query.queries[0].PageSize != 20 || query.queries[1].PageSize != 40 {
		t.Fatalf("应翻倍重查一次，实际入参 %+v", query.queries)
	}
	if len(out.Result.ProgramCards) != 1 || out.Result.ProgramCards[0].ProgramId != 1 {
		t.Fatalf("重查命中未生效: %+v", out.Result.ProgramCards)
	}
	if baseline.saved != 1 || baseline.data["conv-1"] == nil {
		t.Fatalf("实际检索后必须写基线")
	}
}

// TestSearchPrograms_FewResultsNoRelax 验证 1~2 条结果不触发放宽
func TestSearchPrograms_FewResultsNoRelax(t *testing.T) {
	query := &toolFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{toolHit(1, []string{"话剧"}, nil), toolHit(2, []string{"话剧"}, nil)}, nil
	}}
	tool, _, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(query.queries) != 1 {
		t.Fatalf("少量结果不应重查或放宽，实际调用 %d 次", len(query.queries))
	}
	if len(out.Result.Relaxed) != 0 || len(out.Result.ProgramCards) != 2 {
		t.Fatalf("少量结果应原样返回: %+v", out.Result)
	}
}

// TestSearchPrograms_ViewSeparation 验证模型视图截断到 20 条且不含排序理由与生效规格
func TestSearchPrograms_ViewSeparation(t *testing.T) {
	query := &toolFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		limit := 20
		if q.PageSize == 40 {
			limit = 30
		}
		hits := make([]*vo.ProgramHit, 0, limit)
		for i := 0; i < limit; i++ {
			hits = append(hits, toolSoldOutHit(int64(i+1)))
		}
		return hits, nil
	}}
	tool, _, _ := newToolForTest(t, query, nil)

	out, err := tool.Invoke(toolTestCtx(), &SearchProgramsInput{City: "上海"})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(out.Result.FilteredOut) != 30 {
		t.Fatalf("事件侧过滤明细不得截断，实际 %d 条", len(out.Result.FilteredOut))
	}
	if got := strings.Count(out.ModelView, `"reason"`); got != search.FilteredOutModelLimit {
		t.Fatalf("模型视图应截断到 %d 条，实际 %d 条: %s", search.FilteredOutModelLimit, got, out.ModelView)
	}
	for _, forbidden := range []string{"appliedSpec", "rankReasons", "normalized"} {
		if strings.Contains(out.ModelView, forbidden) {
			t.Fatalf("模型视图不应包含 %s", forbidden)
		}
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
	tool, _, _ := newToolForTest(t, query, nil)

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
	got := make([]int64, 0, len(out.Result.ProgramCards))
	for _, card := range out.Result.ProgramCards {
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
	second := query.queries[1]
	if len(second.IncludeTags) != 1 || second.IncludeTags[0].Kind != enum.TagKindGenre {
		t.Fatalf("第二次检索应只带类型标签: %+v", second.IncludeTags)
	}
}
