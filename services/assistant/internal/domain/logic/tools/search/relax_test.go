package search

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

var relaxTestNow = time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))

// relaxFakeQuery 记录每次检索入参并按调用序号返回结果
type relaxFakeQuery struct {
	queries []*vo.ProgramQuery
	respond func(index int) ([]*vo.ProgramHit, error)
}

var _ interface {
	SearchPrograms(context.Context, *vo.ProgramQuery) ([]*vo.ProgramHit, error)
	ListPrograms(context.Context, []int64) ([]*vo.ProgramHit, error)
} = (*relaxFakeQuery)(nil)

func (f *relaxFakeQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	clone := *q
	f.queries = append(f.queries, &clone)
	if f.respond == nil {
		return nil, nil
	}
	return f.respond(len(f.queries) - 1)
}

func (f *relaxFakeQuery) ListPrograms(_ context.Context, _ []int64) ([]*vo.ProgramHit, error) {
	return nil, nil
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

// relaxSpec 构造带时间窗、类型偏好与预算的计划规格
func relaxSpec() *vo.SearchSpec {
	from := time.Date(2026, 7, 4, 0, 0, 0, 0, relaxTestNow.Location())
	to := time.Date(2026, 7, 5, 23, 59, 59, 0, relaxTestNow.Location())
	price := common.RequireFromString("300.00")
	return &vo.SearchSpec{
		City:     "上海",
		DateFrom: &from,
		DateTo:   &to,
		PriceMax: &price,
		Tags: []vo.TagCondition{
			{TagInput: vo.TagInput{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude}, Source: enum.TagSourceConversation},
			{TagInput: vo.TagInput{Kind: enum.TagKindArtist, Value: "某艺人", Polarity: enum.TagPolarityExclude}, Source: enum.TagSourceConversation},
		},
	}
}

// TestRelaxer_DateWindowFirst 验证时间窗放宽命中后不再执行后续步骤
func TestRelaxer_DateWindowFirst(t *testing.T) {
	hit := relaxHit(1, []string{"话剧"}, time.Date(2026, 7, 7, 19, 30, 0, 0, relaxTestNow.Location()))
	query := &relaxFakeQuery{respond: func(_ int) ([]*vo.ProgramHit, error) { return []*vo.ProgramHit{hit}, nil }}
	relaxer := NewRelaxer(3, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), AllowedCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow)

	if !slices.Equal(result.Relaxed, []string{relaxDateWindow}) {
		t.Fatalf("应只应用时间窗放宽，实际 %v", result.Relaxed)
	}
	if len(result.Passed) != 1 || len(query.queries) != 1 {
		t.Fatalf("命中后应及时返回，实际 passed=%d calls=%d", len(result.Passed), len(query.queries))
	}
	if query.queries[0].DateFrom == nil || !query.queries[0].DateFrom.Before(*relaxSpec().DateFrom) {
		t.Fatalf("时间窗未向前扩展: %+v", query.queries[0].DateFrom)
	}
}

// TestRelaxer_IncrementalAndSkip 验证后一步基于前一步、跳过不可应用步骤与城市圈扩展
func TestRelaxer_IncrementalAndSkip(t *testing.T) {
	hit := relaxHit(1, []string{"悬疑"}, time.Date(2026, 7, 7, 19, 30, 0, 0, relaxTestNow.Location()))
	query := &relaxFakeQuery{respond: func(index int) ([]*vo.ProgramHit, error) {
		if index < 2 {
			return nil, nil
		}
		return []*vo.ProgramHit{hit}, nil
	}}
	relaxer := NewRelaxer(3, []string{"苏州", "嘉兴"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), AllowedCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow)

	want := []string{relaxDateWindow, relaxGenrePreference, relaxCityRing}
	if !slices.Equal(result.Relaxed, want) {
		t.Fatalf("放宽维度不符合预期: got %v want %v", result.Relaxed, want)
	}
	if len(query.queries) != 3 {
		t.Fatalf("应重查三次，实际 %d", len(query.queries))
	}
	// 第二步应保留第一步放宽后的时间窗，且去掉类型 include 标签
	second := query.queries[1]
	if second.DateFrom == nil || !second.DateFrom.Before(*relaxSpec().DateFrom) {
		t.Fatalf("第二步未基于放宽后的时间窗: %+v", second.DateFrom)
	}
	if slices.ContainsFunc(second.IncludeTags, func(tag vo.TagCondition) bool { return tag.Kind == enum.TagKindGenre }) {
		t.Fatalf("第二步应去掉类型 include 标签: %+v", second.IncludeTags)
	}
	if !slices.Contains(result.AllowedCities, "苏州") || !slices.Contains(result.AllowedCities, "嘉兴") {
		t.Fatalf("城市圈未扩展: %v", result.AllowedCities)
	}
}

// TestRelaxer_SkipWhenNotApplicable 验证无时间窗、无类型 include、无城市时跳过对应步骤
func TestRelaxer_SkipWhenNotApplicable(t *testing.T) {
	query := &relaxFakeQuery{}
	relaxer := NewRelaxer(3, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: &vo.SearchSpec{}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow)

	if len(result.Relaxed) != 0 || len(query.queries) != 0 {
		t.Fatalf("不可应用的步骤应全部跳过，实际 relaxed=%v calls=%d", result.Relaxed, len(query.queries))
	}
}

// TestRelaxer_BudgetAndExcludeKept 验证预算与避雷不放宽，全部放宽后仍为空
func TestRelaxer_BudgetAndExcludeKept(t *testing.T) {
	// 节目命中避雷艺人，任何放宽都不应让它出现
	hit := relaxHit(1, []string{"话剧"}, time.Date(2026, 7, 7, 19, 30, 0, 0, relaxTestNow.Location()))
	hit.Artists = []string{"某艺人"}
	query := &relaxFakeQuery{respond: func(_ int) ([]*vo.ProgramHit, error) {
		return []*vo.ProgramHit{hit}, nil
	}}
	relaxer := NewRelaxer(3, []string{"苏州"})

	result := relaxer.Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), AllowedCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow)

	if len(result.Passed) != 0 {
		t.Fatalf("避雷条件不得放宽，实际返回 %d 条", len(result.Passed))
	}
	if len(result.Relaxed) != 3 {
		t.Fatalf("三步应全部尝试，实际 %v", result.Relaxed)
	}
}

// TestRelaxer_QueryError 验证重查失败停止放宽且不返回错误
func TestRelaxer_QueryError(t *testing.T) {
	query := &relaxFakeQuery{respond: func(_ int) ([]*vo.ProgramHit, error) {
		return nil, errors.New("下游不可用")
	}}
	result := NewRelaxer(3, nil).Apply(context.Background(), &SearchPlan{
		Spec: relaxSpec(), AllowedCities: []string{"上海"}, PageSize: 20,
	}, query, NewConstraintFilter(), relaxTestNow)

	if len(result.Relaxed) != 1 || len(result.Passed) != 0 {
		t.Fatalf("重查失败应按已应用维度收敛，实际 %v", result.Relaxed)
	}
}
