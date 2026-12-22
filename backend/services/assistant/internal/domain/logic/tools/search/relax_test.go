package search

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

var relaxTestNow = time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))

// relaxFakeQuery 记录每次检索入参并按入参返回结果，支持热门城市并发查询
type relaxFakeQuery struct {
	mu      sync.Mutex
	queries []*vo.ProgramQuery
	respond func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error)
}

var _ interface {
	SearchPrograms(context.Context, *vo.ProgramQuery) ([]*vo.ProgramHit, error)
	ListProgramAttributes(context.Context, []int64) (map[int64]*vo.ProgramHit, error)
	GetProgramDetail(context.Context, int64) (*vo.ProgramHit, error)
} = (*relaxFakeQuery)(nil)

func (f *relaxFakeQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.mu.Lock()
	clone := *q
	f.queries = append(f.queries, &clone)
	f.mu.Unlock()
	if f.respond == nil {
		return nil, nil
	}
	return f.respond(q)
}

func (f *relaxFakeQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *relaxFakeQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// calls 返回按序记录的检索入参副本
func (f *relaxFakeQuery) calls() []*vo.ProgramQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*vo.ProgramQuery(nil), f.queries...)
}

// callsForCity 返回指定城市的检索入参，未命中返回 nil
func (f *relaxFakeQuery) callsForCity(city string) *vo.ProgramQuery {
	for _, q := range f.calls() {
		if q.City == city {
			return q
		}
	}
	return nil
}

// relaxHit 构造可售节目，场次时间为指定日期
func relaxHit(programId int64, genres []string, showTime time.Time) *vo.ProgramHit {
	price := common.RequireFromString("100.00")
	return &vo.ProgramHit{
		ProgramId:  programId,
		Name:       "节目",
		City:       "上海",
		Venue:      "上海大剧院",
		Genres:     genres,
		Listed:     true,
		MinPrice:   &price,
		Categories: []*vo.CategoryItem{{CategoryId: programId * 10, Price: &price, Total: 10, Remain: 5, ShowTimeId: 100}},
		ShowTimes:  []*vo.ShowTimeBrief{{ShowTimeId: 100, ShowTime: showTime}},
	}
}

// relaxHits 构造指定 ID 的节目集合，场次时间统一在放宽后的时间窗内
func relaxHits(ids ...int64) []*vo.ProgramHit {
	hits := make([]*vo.ProgramHit, 0, len(ids))
	for _, id := range ids {
		hits = append(hits, relaxHit(id, []string{"话剧"}, time.Date(2026, 7, 7, 19, 30, 0, 0, relaxTestNow.Location())))
	}
	return hits
}

// relaxSpec 构造带时间窗、类型偏好与预算的计划规格
func relaxSpec() *SearchSpec {
	from := time.Date(2026, 7, 4, 0, 0, 0, 0, relaxTestNow.Location())
	to := time.Date(2026, 7, 5, 23, 59, 59, 0, relaxTestNow.Location())
	price := common.RequireFromString("300.00")
	return &SearchSpec{
		City:     []string{"上海"},
		DateFrom: &from,
		DateTo:   &to,
		PriceMax: &price,
		Tags: []*vo.TagCondition{
			{TagFilter: vo.TagFilter{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude}, Source: enum.TagSourceConversation},
			{TagFilter: vo.TagFilter{Kind: enum.TagKindArtist, Value: "某艺人", Polarity: enum.TagPolarityExclude}, Source: enum.TagSourceConversation},
		},
	}
}

// relaxStepDims 提取步骤维度列表
func relaxStepDims(steps []*vo.RelaxStep) []string {
	dims := make([]string, 0, len(steps))
	for _, step := range steps {
		dims = append(dims, step.Dim)
	}
	return dims
}

// TestSearchPlan_AllowedCities 验证允许城市按规格城市与查询城市集合派生
func TestSearchPlan_AllowedCities(t *testing.T) {
	tests := []struct {
		name string
		plan *SearchPlan
		want []string
	}{
		{
			name: "未指定城市",
			plan: &SearchPlan{Spec: &SearchSpec{}},
		},
		{
			name: "指定城市",
			plan: &SearchPlan{Spec: &SearchSpec{City: []string{"上海市"}, CityMatch: []string{"上海"}}, QueryCities: []string{"上海"}},
			want: []string{"上海"},
		},
		{
			name: "热门城市放宽后",
			plan: &SearchPlan{Spec: &SearchSpec{City: []string{"上海"}}, QueryCities: []string{"上海", "苏州", "嘉兴"}},
			want: []string{"上海", "苏州", "嘉兴"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.plan.allowedCities(); !slices.Equal(got, tt.want) {
				t.Fatalf("允许城市不符: got %v want %v", got, tt.want)
			}
		})
	}
}

// TestRelaxer_DateWindowFirst 验证时间窗达到阈值即停，步骤记录前后通过数与放宽后的绝对时间
func TestRelaxer_DateWindowFirst(t *testing.T) {
	query := &relaxFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return relaxHits(1, 2, 3), nil
	}}
	relaxer := NewRelaxer(3, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 1)

	if result.Outcome != vo.RelaxOutcomeMet {
		t.Fatalf("达到阈值应为 met，实际 %q", result.Outcome)
	}
	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, []string{relaxDateWindow}) {
		t.Fatalf("应只执行时间窗一步，实际 %v", dims)
	}
	step := result.Steps[0]
	if step.Before != 1 || step.After != 3 {
		t.Fatalf("前后通过数不符: %+v", step)
	}
	if step.DateFrom != "2026-07-01 00:00:00" || step.DateTo != "2026-07-08 23:59:59" {
		t.Fatalf("放宽后的时间窗不符: %+v", step)
	}
	calls := query.calls()
	if len(calls) != 1 || len(result.Passed) != 3 {
		t.Fatalf("达到阈值后应立即返回，实际 passed=%d calls=%d", len(result.Passed), len(calls))
	}
	if calls[0].City != "上海" {
		t.Fatalf("默认查询城市应为规格城市，实际 %q", calls[0].City)
	}
	if !slices.Equal(result.AllowedCities, []string{"上海"}) {
		t.Fatalf("未放宽热门城市时允许城市应不变，实际 %v", result.AllowedCities)
	}
}

// TestRelaxer_IncrementalAndSkip 验证后一步基于前一步、热门城市多城并发且合并去重
func TestRelaxer_IncrementalAndSkip(t *testing.T) {
	query := &relaxFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if q.City == "苏州" || q.City == "嘉兴" {
			return relaxHits(1, 2, 3), nil
		}
		return nil, nil
	}}
	relaxer := NewRelaxer(3, []string{"苏州", "嘉兴"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	want := []string{relaxDateWindow, relaxGenrePreference, relaxHotCities}
	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, want) {
		t.Fatalf("放宽维度不符: got %v want %v", dims, want)
	}
	if result.Outcome != vo.RelaxOutcomeMet {
		t.Fatalf("热门城市达到阈值应为 met，实际 %q", result.Outcome)
	}
	// 时间窗与类型各一次单城重查，热门城市一次并发原城市 + 两个热门城市
	if calls := query.calls(); len(calls) != 5 {
		t.Fatalf("应重查五次，实际 %d", len(calls))
	}
	// 第二步应保留第一步放宽后的时间窗，且去掉类型 include 标签
	genreCall := relaxGenreCall(query.calls())
	if genreCall == nil {
		t.Fatal("缺少类型放宽后的检索入参")
	}
	if genreCall.DateFrom == nil || !genreCall.DateFrom.Before(*relaxSpec().DateFrom) {
		t.Fatalf("第二步未基于放宽后的时间窗: %+v", genreCall.DateFrom)
	}
	if slices.ContainsFunc(genreCall.IncludeTags, func(tag *vo.TagCondition) bool { return tag.Kind == enum.TagKindGenre }) {
		t.Fatalf("第二步应去掉类型 include 标签: %+v", genreCall.IncludeTags)
	}
	// 两个热门城市返回同一节目，合并后按节目 ID 去重
	if len(result.Passed) != 3 {
		t.Fatalf("热门城市合并应按节目 ID 去重，实际 %d 条", len(result.Passed))
	}
	if result.Steps[2].Before != 0 || result.Steps[2].After != 3 {
		t.Fatalf("热门城市前后通过数不符: %+v", result.Steps[2])
	}
	if !slices.Equal(result.Steps[2].Cities, []string{"上海", "苏州", "嘉兴"}) {
		t.Fatalf("城市集合应原城市在前: %+v", result.Steps[2].Cities)
	}
	if !slices.Contains(result.AllowedCities, "苏州") || !slices.Contains(result.AllowedCities, "嘉兴") {
		t.Fatalf("热门城市未扩展: %v", result.AllowedCities)
	}
}

// relaxGenreCall 取最后一次不带类型 include 标签的检索入参
func relaxGenreCall(calls []*vo.ProgramQuery) *vo.ProgramQuery {
	var found *vo.ProgramQuery
	for _, call := range calls {
		if slices.ContainsFunc(call.IncludeTags, func(tag *vo.TagCondition) bool { return tag.Kind == enum.TagKindGenre }) {
			continue
		}
		found = call
	}
	return found
}

// TestRelaxer_SkipWhenNotApplicable 验证无时间窗、无类型 include、无城市时没有任何可用维度
func TestRelaxer_SkipWhenNotApplicable(t *testing.T) {
	query := &relaxFakeQuery{}
	relaxer := NewRelaxer(3, nil)

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if result.Outcome != vo.RelaxOutcomeNoRelaxableDimension {
		t.Fatalf("没有可用维度应为 no_relaxable_dimension，实际 %q", result.Outcome)
	}
	if len(result.Steps) != 0 || len(query.calls()) != 0 {
		t.Fatalf("不可应用的步骤应全部跳过，实际 steps=%v calls=%d", relaxStepDims(result.Steps), len(query.calls()))
	}
	if result.Steps == nil {
		t.Fatal("未放宽时步骤应为空数组而非 nil")
	}
}

// TestRelaxer_DateWidenDisabled 验证日期扩展天数为 0 时时间窗步骤不可用
func TestRelaxer_DateWidenDisabled(t *testing.T) {
	query := &relaxFakeQuery{}
	result := NewRelaxer(0, nil).Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, []string{relaxGenrePreference}) {
		t.Fatalf("日期扩展为 0 时不应执行时间窗放宽，实际 %v", dims)
	}
	if result.Outcome != vo.RelaxOutcomeExhausted {
		t.Fatalf("可用步骤执行完仍不足应为 exhausted，实际 %q", result.Outcome)
	}
}

// TestRelaxer_BudgetAndExcludeKept 验证预算与避雷不放宽，全部放宽后仍为空
func TestRelaxer_BudgetAndExcludeKept(t *testing.T) {
	// 节目命中避雷艺人，任何放宽都不应让它出现
	hit := relaxHit(1, []string{"话剧"}, time.Date(2026, 7, 7, 19, 30, 0, 0, relaxTestNow.Location()))
	hit.Artists = []string{"某艺人"}
	query := &relaxFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{hit}, nil
	}}
	relaxer := NewRelaxer(3, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if len(result.Passed) != 0 {
		t.Fatalf("避雷条件不得放宽，实际返回 %d 条", len(result.Passed))
	}
	if dims := relaxStepDims(result.Steps); len(dims) != 3 {
		t.Fatalf("三步应全部尝试，实际 %v", dims)
	}
	if result.Outcome != vo.RelaxOutcomeExhausted {
		t.Fatalf("放宽耗尽应为 exhausted，实际 %q", result.Outcome)
	}
}

// TestRelaxer_QueryError 验证重查失败停止放宽且不返回错误
func TestRelaxer_QueryError(t *testing.T) {
	query := &relaxFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return nil, errors.New("下游不可用")
	}}
	result := NewRelaxer(3, nil).Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, []string{relaxDateWindow}) {
		t.Fatalf("重查失败应按已执行步骤收敛，实际 %v", dims)
	}
	if result.Steps[0].Before != 0 || result.Steps[0].After != 0 {
		t.Fatalf("失败步骤的通过数应保持不变: %+v", result.Steps[0])
	}
	if result.Outcome != vo.RelaxOutcomeExhausted || len(result.Passed) != 0 {
		t.Fatalf("失败应按 exhausted 收敛，实际 outcome=%q passed=%d", result.Outcome, len(result.Passed))
	}
}

// TestRelaxer_HotCitiesAppliesToAnyCity 验证任何查询城市都扩展到热门城市池，原城市保留在最前
func TestRelaxer_HotCitiesAppliesToAnyCity(t *testing.T) {
	query := &relaxFakeQuery{}
	relaxer := NewRelaxer(0, []string{"上海", "广州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{City: []string{"北京"}}, QueryCities: []string{"北京"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, []string{relaxHotCities}) {
		t.Fatalf("任何城市都应放宽热门城市，实际 %v", dims)
	}
	if want := []string{"北京", "上海", "广州"}; !slices.Equal(result.Steps[0].Cities, want) {
		t.Fatalf("原城市应在热门城市前: %v", result.Steps[0].Cities)
	}
	if want := []string{"北京", "上海", "广州"}; !slices.Equal(result.AllowedCities, want) {
		t.Fatalf("允许城市应同步扩展: %v", result.AllowedCities)
	}
	if calls := query.calls(); len(calls) != 3 {
		t.Fatalf("应检索原城市与两个热门城市，实际 %d 次", len(calls))
	}
}

// TestRelaxer_HotCitiesPartialFailure 验证热门城市部分城市失败时跳过失败城市继续返回热门城市结果
func TestRelaxer_HotCitiesPartialFailure(t *testing.T) {
	neighborHit := relaxHit(9, []string{"话剧"}, time.Date(2026, 7, 4, 19, 30, 0, 0, relaxTestNow.Location()))
	neighborHit.City = "嘉兴"
	query := &relaxFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if q.City == "苏州" {
			return nil, errors.New("下游不可用")
		}
		if q.City == "嘉兴" {
			return []*vo.ProgramHit{neighborHit}, nil
		}
		return nil, nil
	}}
	relaxer := NewRelaxer(3, []string{"苏州", "嘉兴"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{City: []string{"上海"}}, QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, []string{relaxHotCities}) {
		t.Fatalf("部分城市失败仍应记录热门城市步骤，实际 %v", dims)
	}
	if result.Steps[0].Before != 0 || result.Steps[0].After != 1 {
		t.Fatalf("热门城市前后通过数不符: %+v", result.Steps[0])
	}
	if len(result.Passed) != 1 || result.Passed[0].ProgramId != 9 {
		t.Fatalf("应返回成功热门城市的节目，实际 %+v", result.Passed)
	}
	if result.Outcome != vo.RelaxOutcomeExhausted {
		t.Fatalf("未达到阈值应为 exhausted，实际 %q", result.Outcome)
	}
}

// TestRelaxer_HotCitiesAllFailed 验证热门城市全部城市失败时视为该步未应用
func TestRelaxer_HotCitiesAllFailed(t *testing.T) {
	query := &relaxFakeQuery{respond: func(_ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		return nil, errors.New("下游不可用")
	}}
	relaxer := NewRelaxer(3, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{City: []string{"上海"}}, QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if len(result.Steps) != 0 {
		t.Fatalf("全部城市失败不应记录步骤，实际 %v", relaxStepDims(result.Steps))
	}
	if result.Outcome != vo.RelaxOutcomeExhausted {
		t.Fatalf("存在可用但失败的维度应为 exhausted，实际 %q", result.Outcome)
	}
	if len(query.calls()) != 2 {
		t.Fatalf("应对原城市与热门城市各检索一次，实际 %d 次", len(query.calls()))
	}
}

// TestRelaxer_HotCitiesUsesCityMatch 断言查询城市取城市的内部匹配值
func TestRelaxer_HotCitiesUsesCityMatch(t *testing.T) {
	neighborHit := relaxHit(9, []string{"话剧"}, time.Date(2026, 7, 4, 19, 30, 0, 0, relaxTestNow.Location()))
	neighborHit.City = "苏州"
	query := &relaxFakeQuery{respond: func(q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
		if q.City == "苏州" {
			return []*vo.ProgramHit{neighborHit}, nil
		}
		return nil, nil
	}}
	relaxer := NewRelaxer(0, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{City: []string{"上海市"}, CityMatch: []string{"上海"}}, QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if len(result.Steps) != 1 || result.Steps[0].Dim != relaxHotCities {
		t.Fatalf("查询城市应使用规范值并放宽热门城市，实际 %v", relaxStepDims(result.Steps))
	}
	if !slices.Equal(result.Steps[0].Cities, []string{"上海", "苏州"}) {
		t.Fatalf("查询城市应使用规范值且原城市在前: %v", result.Steps[0].Cities)
	}
	if len(result.Passed) != 1 || result.Passed[0].ProgramId != 9 {
		t.Fatalf("应返回热门城市节目: %+v", result.Passed)
	}
}

// TestRelaxer_HotCitiesWithoutCity 验证未指定城市时兜底检索热门城市，白名单保持不限
func TestRelaxer_HotCitiesWithoutCity(t *testing.T) {
	query := &relaxFakeQuery{}
	relaxer := NewRelaxer(0, []string{"北京", "上海"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	if dims := relaxStepDims(result.Steps); !slices.Equal(dims, []string{relaxHotCities}) {
		t.Fatalf("未指定城市也应兜底放宽热门城市，实际 %v", dims)
	}
	if want := []string{"北京", "上海"}; !slices.Equal(result.Steps[0].Cities, want) {
		t.Fatalf("兜底城市应为热门城市池: %v", result.Steps[0].Cities)
	}
	if result.AllowedCities != nil {
		t.Fatalf("未指定城市时白名单应保持不限，实际 %v", result.AllowedCities)
	}
	if calls := query.calls(); len(calls) != 2 {
		t.Fatalf("应只检索热门城市，实际 %d 次", len(calls))
	}
}

// TestRelaxer_HotCitiesCappedAndDeduplicated 验证热门城市封顶 8 个且与原城市去重
func TestRelaxer_HotCitiesCappedAndDeduplicated(t *testing.T) {
	query := &relaxFakeQuery{}
	cities := []string{"北京", "上海", "广州", "深圳", "杭州", "南京", "成都", "武汉", "西安", "重庆"}
	relaxer := NewRelaxer(0, cities)

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &SearchSpec{City: []string{"上海"}}, QueryCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow, 3, 0)

	want := []string{"上海", "北京", "广州", "深圳", "杭州", "南京", "成都", "武汉"}
	if !slices.Equal(result.Steps[0].Cities, want) {
		t.Fatalf("热门城市应封顶 8 个且去重原城市: %v", result.Steps[0].Cities)
	}
	if calls := query.calls(); len(calls) != len(want) {
		t.Fatalf("应按去重后城市数检索，实际 %d 次", len(calls))
	}
}

// TestRelaxer_HotCitiesCapWithUserCities 验证用户多城优先保留，热门城市补足后封顶 8 个
func TestRelaxer_HotCitiesCapWithUserCities(t *testing.T) {
	userCities := []string{"上海", "北京", "广州"}
	spec := &SearchSpec{City: userCities, CityMatch: userCities}
	plan := &SearchPlan{Spec: spec, QueryCities: spec.QueryCities(), PageSize: 20}
	relaxer := NewRelaxer(3, []string{"上海", "苏州", "嘉兴", "南京", "杭州", "成都", "武汉", "天津", "重庆"})
	if !relaxer.applyRelaxHotCities(plan) {
		t.Fatalf("热门城市池非空时应适用放宽")
	}
	want := []string{"上海", "北京", "广州", "苏州", "嘉兴", "南京", "杭州", "成都"}
	if !slices.Equal(plan.QueryCities, want) {
		t.Fatalf("用户城市应优先且总数封顶 8: got %v want %v", plan.QueryCities, want)
	}
}
