package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// fakeProgramDetailQuery 详情端口替身：前两个方法恒返回 nil，详情按预设命中与错误返回并记录调用
type fakeProgramDetailQuery struct {
	hit   *vo.ProgramHit
	err   error
	calls int
	gotId int64
}

var _ adapter.ProgramQueryClient = (*fakeProgramDetailQuery)(nil)

func (f *fakeProgramDetailQuery) SearchPrograms(_ context.Context, _ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *fakeProgramDetailQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *fakeProgramDetailQuery) GetProgramDetail(_ context.Context, programId int64) (*vo.ProgramHit, error) {
	f.calls++
	f.gotId = programId
	return f.hit, f.err
}

// detailTestZone 详情用例统一使用的 UTC+8 时区
var detailTestZone = time.FixedZone("UTC+8", 8*60*60)

// detailTestHit 构造含两个场次、两个票档的节目详情，简介取入参全文
func detailTestHit(programId int64, description string) *vo.ProgramHit {
	priceA := common.RequireFromString("199.00")
	priceB := common.RequireFromString("99.50")
	return &vo.ProgramHit{
		ProgramId:     programId,
		Name:          "暗恋桃花源",
		Description:   description,
		City:          "上海",
		Venue:         "上海大剧院",
		Artists:       []string{"赖声川", "黄磊"},
		Genres:        []string{"话剧"},
		Listed:        true,
		MinPrice:      &priceB,
		SaleStartTime: time.Date(2026, 11, 1, 10, 0, 0, 0, detailTestZone),
		LimitPerUser:  4,
		ShowTimes: []*vo.ShowTimeBrief{
			{ShowTimeId: 11, ShowTime: time.Date(2026, 11, 20, 19, 30, 0, 0, detailTestZone)},
			{ShowTimeId: 12, ShowTime: time.Date(2026, 11, 21, 14, 0, 0, 0, detailTestZone)},
		},
		Categories: []*vo.CategoryItem{
			{CategoryId: 201, ShowTimeId: 11, Name: "A档", Price: &priceA, Total: 100, Remain: 42},
			{CategoryId: 202, ShowTimeId: 12, Name: "B档", Price: &priceB, Total: 200, Remain: 0},
		},
	}
}

// detailCase 详情工具的单条用例
type detailCase struct {
	name      string
	programId int64
	hit       *vo.ProgramHit
	clientErr error
	wantErr   string // 期望错误文本子串，空表示期望成功
	wantCalls int    // 期望详情端口调用次数
	verify    func(t *testing.T, out *ToolOutput, client *fakeProgramDetailQuery)
}

// TestGetProgramDetail 表驱动覆盖成功、空集合、非法 ID 与节目不存在四类分支
func TestGetProgramDetail(t *testing.T) {
	description := strings.Repeat("演", 500)
	tests := []detailCase{
		{
			name:      "成功返回简介全文与场次票档",
			programId: 9001,
			hit:       detailTestHit(9001, description),
			wantCalls: 1,
			verify: func(t *testing.T, out *ToolOutput, client *fakeProgramDetailQuery) {
				t.Helper()
				if client.gotId != 9001 {
					t.Fatalf("应把节目 ID 原样下发端口，实际 %d", client.gotId)
				}
				var view ProgramDetailOutput
				if err := json.Unmarshal([]byte(out.ModelView), &view); err != nil {
					t.Fatalf("模型视图反序列化失败: %v", err)
				}
				if view.ProgramId != 9001 || view.Title != "暗恋桃花源" || view.City != "上海" || view.Venue != "上海大剧院" {
					t.Fatalf("基础字段不符: %+v", view)
				}
				if view.Description != description || utf8.RuneCountInString(view.Description) != 500 {
					t.Fatalf("简介必须为完整 500 字，实际 %d 字", utf8.RuneCountInString(view.Description))
				}
				if len(view.Artists) != 2 || len(view.Genres) != 1 {
					t.Fatalf("艺人与类型不符: %+v %+v", view.Artists, view.Genres)
				}
				if view.SaleStartTime != "2026-11-01 10:00:00" {
					t.Fatalf("开售时间应为 UTC+8 字符串，实际 %s", view.SaleStartTime)
				}
				if view.LimitPerUser != 4 {
					t.Fatalf("限购不符: %d", view.LimitPerUser)
				}
				if len(view.ShowTimes) != 2 {
					t.Fatalf("场次应为 2 条: %+v", view.ShowTimes)
				}
				if view.ShowTimes[0].ShowTimeId != 11 || view.ShowTimes[0].ShowTime != "2026-11-20 19:30:00" ||
					view.ShowTimes[1].ShowTimeId != 12 || view.ShowTimes[1].ShowTime != "2026-11-21 14:00:00" {
					t.Fatalf("场次字段不符: %+v", view.ShowTimes)
				}
				if len(view.Categories) != 2 {
					t.Fatalf("票档应为 2 条: %+v", view.Categories)
				}
				first := view.Categories[0]
				if first.CategoryId != 201 || first.Name != "A档" || first.Price == nil ||
					!first.Price.Equal(common.RequireFromString("199.00")) || first.Remain != 42 || first.ShowTimeId != 11 {
					t.Fatalf("首个票档字段不符: %+v", first)
				}
				second := view.Categories[1]
				if second.CategoryId != 202 || second.Name != "B档" || second.Price == nil ||
					!second.Price.Equal(common.RequireFromString("99.50")) || second.Remain != 0 || second.ShowTimeId != 12 {
					t.Fatalf("第二个票档字段不符: %+v", second)
				}
				data, err := json.Marshal(out.Result)
				if err != nil {
					t.Fatalf("事件载荷序列化失败: %v", err)
				}
				if string(data) != `{"tool":"get_program_detail"}` {
					t.Fatalf("事件载荷只应含工具名，实际 %s", data)
				}
			},
		},
		{
			name:      "空场次与空票档返回空数组",
			programId: 9002,
			hit: &vo.ProgramHit{
				ProgramId: 9002,
				Name:      "无票档节目",
				City:      "北京",
				Venue:     "保利剧院",
				Listed:    true,
			},
			wantCalls: 1,
			verify: func(t *testing.T, out *ToolOutput, _ *fakeProgramDetailQuery) {
				t.Helper()
				for _, want := range []string{`"showTimes":[]`, `"categories":[]`, `"artists":[]`, `"genres":[]`} {
					if !strings.Contains(out.ModelView, want) {
						t.Fatalf("模型视图应含 %s 而非 null: %s", want, out.ModelView)
					}
				}
				if strings.Contains(out.ModelView, "null") {
					t.Fatalf("模型视图不应出现 null: %s", out.ModelView)
				}
			},
		},
		{
			name:      "节目 ID 为零",
			programId: 0,
			wantErr:   "节目 ID 必须大于 0",
			wantCalls: 0,
		},
		{
			name:      "节目 ID 为负数",
			programId: -5,
			wantErr:   "节目 ID 必须大于 0",
			wantCalls: 0,
		},
		{
			name:      "节目不存在",
			programId: 9003,
			clientErr: common.NewBizError(3202, "节目不存在"),
			wantErr:   "3202",
			wantCalls: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeProgramDetailQuery{hit: tc.hit, err: tc.clientErr}
			tool := NewGetProgramDetailTool(client)
			out, err := tool.Invoke(context.Background(), &ProgramDetailInput{ProgramId: tc.programId})
			if client.calls != tc.wantCalls {
				t.Fatalf("详情端口调用次数应为 %d，实际 %d", tc.wantCalls, client.calls)
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("应返回含 %q 的错误，实际 %v", tc.wantErr, err)
				}
				if out != nil {
					t.Fatalf("错误分支不应产出双视图: %+v", out)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应返回错误: %v", err)
			}
			if out == nil {
				t.Fatalf("成功分支必须产出双视图")
			}
			tc.verify(t, out, client)
		})
	}
}
