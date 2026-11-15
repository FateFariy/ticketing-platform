package rpc

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// fakeProgramClient 手写的 program 客户端替身，只驱动被测的检索、批量取回与批量归一方法
type fakeProgramClient struct {
	searchReq        *pb.SearchProgramsReq
	searchResp       *pb.SearchProgramsResp
	searchErr        error
	listReq          *pb.ListProgramsReq
	listResp         *pb.ListProgramsResp
	listErr          error
	normalizeTagsReq *pb.NormalizeTagsReq
	normalizeTagsRes *pb.NormalizeTagsResp
	normalizeTagsErr error
}

var _ pb.ProgramClient = (*fakeProgramClient)(nil)

func (f *fakeProgramClient) LockSeats(context.Context, *pb.LockSeatsReq, ...grpc.CallOption) (*pb.LockSeatsResp, error) {
	return nil, nil
}

func (f *fakeProgramClient) OperateSeats(context.Context, *pb.OperateSeatsReq, ...grpc.CallOption) (*pb.OperateSeatsResp, error) {
	return nil, nil
}

func (f *fakeProgramClient) Remain(context.Context, *pb.RemainReq, ...grpc.CallOption) (*pb.RemainResp, error) {
	return nil, nil
}

func (f *fakeProgramClient) InitProgram(context.Context, *pb.InitProgramReq, ...grpc.CallOption) (*pb.InitProgramResp, error) {
	return nil, nil
}

func (f *fakeProgramClient) SearchPrograms(_ context.Context, in *pb.SearchProgramsReq, _ ...grpc.CallOption) (*pb.SearchProgramsResp, error) {
	f.searchReq = in
	return f.searchResp, f.searchErr
}

func (f *fakeProgramClient) ListPrograms(_ context.Context, in *pb.ListProgramsReq, _ ...grpc.CallOption) (*pb.ListProgramsResp, error) {
	f.listReq = in
	return f.listResp, f.listErr
}

func (f *fakeProgramClient) GetProgramDetail(context.Context, *pb.GetProgramDetailReq, ...grpc.CallOption) (*pb.GetProgramDetailResp, error) {
	return nil, nil
}

// NormalizeTag 单值归一不在用例中驱动，返回空成功响应
func (f *fakeProgramClient) NormalizeTag(context.Context, *pb.NormalizeTagReq,
	...grpc.CallOption) (*pb.NormalizeTagResp, error) {
	return &pb.NormalizeTagResp{Code: 0}, nil
}

// NormalizeTags 记录批量归一入参并返回预设响应
func (f *fakeProgramClient) NormalizeTags(_ context.Context, in *pb.NormalizeTagsReq,
	_ ...grpc.CallOption) (*pb.NormalizeTagsResp, error) {
	f.normalizeTagsReq = in
	if f.normalizeTagsRes == nil && f.normalizeTagsErr == nil {
		return &pb.NormalizeTagsResp{Code: 0}, nil
	}
	return f.normalizeTagsRes, f.normalizeTagsErr
}

func (f *fakeProgramClient) Recover(context.Context, *pb.RecoverReq, ...grpc.CallOption) (*pb.RecoverResp, error) {
	return nil, nil
}

func (f *fakeProgramClient) RestoreRecord(context.Context, *pb.RestoreRecordReq, ...grpc.CallOption) (*pb.RestoreRecordResp, error) {
	return nil, nil
}

// newTestProgramHit 构造一条字段完整的 pb 节目摘要
func newTestProgramHit() *pb.ProgramSummary {
	return &pb.ProgramSummary{
		ProgramId:     34,
		Title:         "暗恋桃花源",
		City:          "上海",
		Venue:         "上剧场",
		Artists:       []string{"赖声川", "丁乃竺"},
		Genres:        []string{"话剧"},
		Listed:        1,
		SaleStartTime: "2026-05-01 10:00:00",
		LimitPerUser:  2,
		MinPrice:      "180.00",
		Categories: []*pb.ProgramCategorySummary{{
			TicketCategoryId: 56,
			Name:             "A 区",
			Price:            "280.50",
			Total:            100,
			Remain:           12,
			ShowTimeId:       78,
		}},
		ShowTimes: []*pb.ShowTimeInfo{{ShowTimeId: 78, ShowTime: "2026-05-20 19:30:00"}},
	}
}

// TestProgramClientSearchProgramsRequest 断言检索入参映射与 include 标签拆分
func TestProgramClientSearchProgramsRequest(t *testing.T) {
	fake := &fakeProgramClient{searchResp: &pb.SearchProgramsResp{}}
	client := NewProgramClient(fake)
	// UTC 04-30 17:00 对应 UTC+8 05-01 01:00，用于断言日期按 UTC+8 输出
	from := time.Date(2026, 4, 30, 17, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 1, 16, 0, 0, 0, time.UTC)
	priceMax := common.RequireFromString("500")
	q := &vo.ProgramQuery{
		Keyword:  "桃花源",
		City:     "上海",
		DateFrom: &from,
		DateTo:   &to,
		PriceMax: &priceMax,
		IncludeTags: []vo.TagCondition{
			// 原话与内部匹配值不一致时按匹配值下推
			{TagInput: vo.TagInput{Kind: enum.TagKindGenre, Value: "话剧剧", Polarity: enum.TagPolarityInclude}, MatchValue: "话剧"},
			{TagInput: vo.TagInput{Kind: enum.TagKindVenue, Value: "上剧场", Polarity: enum.TagPolarityInclude}},
			{TagInput: vo.TagInput{Kind: enum.TagKindArtist, Value: "赖声川", Polarity: enum.TagPolarityInclude}},
			{TagInput: vo.TagInput{Kind: enum.TagKindGenre, Value: "喜剧", Polarity: enum.TagPolarityExclude}},
		},
		Page:     2,
		PageSize: 20,
	}

	if _, err := client.SearchPrograms(context.Background(), q); err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	req := fake.searchReq
	if req.GetKeyword() != "桃花源" || req.GetCity() != "上海" ||
		req.GetPage() != 2 || req.GetPageSize() != 20 {
		t.Errorf("检索基础字段映射错误: %+v", req)
	}
	if len(req.GetGenres()) != 1 || req.GetGenres()[0] != "话剧" {
		t.Errorf("类型标签应按内部匹配值下推且只保留 include，实际 %v", req.GetGenres())
	}
	if len(req.GetVenues()) != 1 || req.GetVenues()[0] != "上剧场" {
		t.Errorf("场馆标签映射错误: %v", req.GetVenues())
	}
	if len(req.GetArtists()) != 1 || req.GetArtists()[0] != "赖声川" {
		t.Errorf("艺人标签映射错误: %v", req.GetArtists())
	}
	if req.GetDateFrom() != "2026-05-01" || req.GetDateTo() != "2026-06-02" {
		t.Errorf("日期应按 UTC+8 输出 YYYY-MM-DD，实际 from=%q to=%q", req.GetDateFrom(), req.GetDateTo())
	}
	if req.GetPriceMax() != "500" {
		t.Errorf("预算上限应映射为十进制字符串，实际 %q", req.GetPriceMax())
	}
}

// TestProgramClientSearchProgramsMapping 断言响应字段完整映射
func TestProgramClientSearchProgramsMapping(t *testing.T) {
	fake := &fakeProgramClient{searchResp: &pb.SearchProgramsResp{
		Code:     0,
		Programs: []*pb.ProgramSummary{newTestProgramHit()},
	}}
	hits, err := NewProgramClient(fake).SearchPrograms(context.Background(), &vo.ProgramQuery{})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("应返回一条命中，实际 %d", len(hits))
	}
	hit := hits[0]
	if hit.ProgramId != 34 || hit.Name != "暗恋桃花源" || hit.City != "上海" || hit.Venue != "上剧场" {
		t.Errorf("节目基础字段映射错误: %+v", hit)
	}
	if len(hit.Artists) != 2 || hit.Artists[0] != "赖声川" || len(hit.Genres) != 1 || hit.Genres[0] != "话剧" {
		t.Errorf("艺人或类型映射错误: %+v", hit)
	}
	if !hit.Listed || hit.LimitPerUser != 2 {
		t.Errorf("上架标记或限购映射错误: %+v", hit)
	}
	if hit.MinPrice == nil || !hit.MinPrice.Equal(common.RequireFromString("180.00")) {
		t.Errorf("最低价映射错误: %v", hit.MinPrice)
	}
	if hit.SaleStartTime.IsZero() || hit.SaleStartTime.Format(time.DateTime) != "2026-05-01 10:00:00" {
		t.Errorf("开售时间映射错误: %v", hit.SaleStartTime)
	}
	if len(hit.Categories) != 1 {
		t.Fatalf("票档数量错误: %d", len(hit.Categories))
	}
	category := hit.Categories[0]
	if category.CategoryId != 56 || category.Name != "A 区" || category.Total != 100 ||
		category.Remain != 12 || category.ShowTimeId != 78 {
		t.Errorf("票档字段映射错误: %+v", category)
	}
	if category.Price == nil || !category.Price.Equal(common.RequireFromString("280.50")) {
		t.Errorf("票档单价映射错误: %v", category.Price)
	}
	if len(hit.ShowTimes) != 1 || hit.ShowTimes[0].ShowTimeId != 78 ||
		hit.ShowTimes[0].ShowTime.Format(time.DateTime) != "2026-05-20 19:30:00" {
		t.Errorf("场次映射错误: %+v", hit.ShowTimes)
	}
}

// TestProgramClientListProgramsMapping 断言批量取回的请求与映射
func TestProgramClientListProgramsMapping(t *testing.T) {
	fake := &fakeProgramClient{listResp: &pb.ListProgramsResp{Programs: []*pb.ProgramSummary{newTestProgramHit()}}}
	hits, err := NewProgramClient(fake).ListPrograms(context.Background(), []int64{34, 35})
	if err != nil {
		t.Fatalf("批量取回失败: %v", err)
	}
	if len(fake.listReq.GetProgramIds()) != 2 || fake.listReq.GetProgramIds()[0] != 34 {
		t.Errorf("批量取回入参错误: %+v", fake.listReq)
	}
	if len(hits) != 1 || hits[0].Name != "暗恋桃花源" || len(hits[0].Categories) != 1 {
		t.Errorf("批量取回映射错误: %+v", hits)
	}
}

// TestProgramClientBizError 断言下游业务码原样透传
func TestProgramClientBizError(t *testing.T) {
	tests := []struct {
		name   string
		client *fakeProgramClient
	}{
		{name: "检索业务错误", client: &fakeProgramClient{searchResp: &pb.SearchProgramsResp{Code: 3201, Msg: "城市不支持"}}},
		{name: "批量取回业务错误", client: &fakeProgramClient{listResp: &pb.ListProgramsResp{Code: 3202, Msg: "节目不存在"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewProgramClient(tt.client)
			var err error
			if tt.client.searchResp != nil {
				_, err = client.SearchPrograms(context.Background(), &vo.ProgramQuery{})
			} else {
				_, err = client.ListPrograms(context.Background(), []int64{1})
			}
			var bizErr *common.BizError
			if !errors.As(err, &bizErr) {
				t.Fatalf("应返回业务错误，实际 %v", err)
			}
			expected := tt.client.searchResp
			if expected != nil && bizErr.Code != int(expected.GetCode()) {
				t.Errorf("错误码应透传 %d，实际 %d", expected.GetCode(), bizErr.Code)
			}
			if expected == nil && bizErr.Code != int(tt.client.listResp.GetCode()) {
				t.Errorf("错误码应透传 %d，实际 %d", tt.client.listResp.GetCode(), bizErr.Code)
			}
		})
	}
}

// TestProgramClientTransportError 断言传输错误统一映射为不可用
func TestProgramClientTransportError(t *testing.T) {
	client := NewProgramClient(&fakeProgramClient{
		searchErr: errors.New("连接被拒绝"),
		listErr:   errors.New("连接被拒绝"),
	})
	var bizErr *common.BizError
	if _, err := client.SearchPrograms(context.Background(), &vo.ProgramQuery{}); !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("检索传输错误应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
	if _, err := client.ListPrograms(context.Background(), []int64{1}); !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("批量取回传输错误应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
}

// TestProgramClientInvalidField 断言金额与时间解析失败时返回错误
func TestProgramClientInvalidField(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*pb.ProgramSummary)
	}{
		{name: "最低价非法", mutate: func(s *pb.ProgramSummary) { s.MinPrice = "abc" }},
		{name: "开售时间非法", mutate: func(s *pb.ProgramSummary) { s.SaleStartTime = "2026/05/01 10:00:00" }},
		{name: "票档单价非法", mutate: func(s *pb.ProgramSummary) { s.Categories[0].Price = "abc" }},
		{name: "场次时间非法", mutate: func(s *pb.ProgramSummary) { s.ShowTimes[0].ShowTime = "not-a-time" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := newTestProgramHit()
			tt.mutate(summary)
			fake := &fakeProgramClient{searchResp: &pb.SearchProgramsResp{Programs: []*pb.ProgramSummary{summary}}}
			if _, err := NewProgramClient(fake).SearchPrograms(context.Background(), &vo.ProgramQuery{}); err == nil {
				t.Fatal("解析失败应返回错误")
			}
		})
	}
}

// newNormalizeTagsResp 按取值数量构造等长的批量归一成功响应，values[i] 的候选为 candidates[i]
func newNormalizeTagsResp(candidates ...[]string) *pb.NormalizeTagsResp {
	resp := &pb.NormalizeTagsResp{Code: 0}
	for _, item := range candidates {
		resp.Items = append(resp.Items, &pb.NormalizeTagCandidates{Candidates: item})
	}
	return resp
}

// TestProgramClientNormalizeTagsSingleValue 断言单值批量归一按维度翻译并取回候选
func TestProgramClientNormalizeTagsSingleValue(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: newNormalizeTagsResp([]string{"恐怖", "恐怖片"})}
	candidates, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"恐怖片"})
	if err != nil {
		t.Fatalf("单值归一失败: %v", err)
	}
	if len(candidates) != 1 || !reflect.DeepEqual(candidates[0], []string{"恐怖", "恐怖片"}) {
		t.Fatalf("单值候选不符: %+v", candidates)
	}
	req := fake.normalizeTagsReq
	if req.GetDimension() != pb.TagDimension_TAG_DIMENSION_GENRE {
		t.Errorf("维度应翻译为 GENRE，实际 %v", req.GetDimension())
	}
	if len(req.GetValues()) != 1 || req.GetValues()[0] != "恐怖片" {
		t.Errorf("批量入参不符: %v", req.GetValues())
	}
}

// TestProgramClientNormalizeTagsBatchValues 断言批量多值一次请求并逐项返回，nil 项输出空切片
func TestProgramClientNormalizeTagsBatchValues(t *testing.T) {
	resp := &pb.NormalizeTagsResp{
		Items: []*pb.NormalizeTagCandidates{
			{Candidates: []string{"上海"}},
			nil,
			{Candidates: []string{}},
		},
	}
	fake := &fakeProgramClient{normalizeTagsRes: resp}
	candidates, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKindCity, []string{"沪", "未知", ""})
	if err != nil {
		t.Fatalf("批量归一失败: %v", err)
	}
	if fake.normalizeTagsReq.GetDimension() != pb.TagDimension_TAG_DIMENSION_CITY {
		t.Errorf("城市维度应翻译为 CITY，实际 %v", fake.normalizeTagsReq.GetDimension())
	}
	if len(fake.normalizeTagsReq.GetValues()) != 3 {
		t.Errorf("批量入参应一次传递全部取值: %v", fake.normalizeTagsReq.GetValues())
	}
	want := [][]string{{"上海"}, {}, {}}
	if len(candidates) != len(want) {
		t.Fatalf("候选数组长度应与入参等长: %+v", candidates)
	}
	for i := range want {
		if !reflect.DeepEqual(candidates[i], want[i]) {
			t.Errorf("第 %d 项候选不符: got %+v, want %+v", i, candidates[i], want[i])
		}
	}
}

// TestProgramClientNormalizeTagsEmptyValues 断言空入参不发起请求且不报错
func TestProgramClientNormalizeTagsEmptyValues(t *testing.T) {
	fake := &fakeProgramClient{}
	candidates, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKindGenre, nil)
	if err != nil {
		t.Fatalf("空入参不应报错: %v", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("空入参应返回空结果: %+v", candidates)
	}
	if fake.normalizeTagsReq != nil {
		t.Fatalf("空入参不应发起请求: %+v", fake.normalizeTagsReq)
	}
}

// TestProgramClientNormalizeTagsBizError 断言下游业务码与消息原样透传
func TestProgramClientNormalizeTagsBizError(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Code: 3203, Msg: "维度不支持"}}
	_, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"话剧"})
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) {
		t.Fatalf("应返回业务错误，实际 %v", err)
	}
	if bizErr.Code != 3203 || bizErr.Msg != "维度不支持" {
		t.Fatalf("业务错误应原样透传: %+v", bizErr)
	}
}

// TestProgramClientNormalizeTagsTransportError 断言传输错误映射为不可用
func TestProgramClientNormalizeTagsTransportError(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsErr: errors.New("连接被拒绝")}
	_, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"话剧"})
	if !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("传输错误应映射为不可用，实际 %v", err)
	}
}

// TestProgramClientNormalizeTagsItemsMismatch 断言返回项数与入参不符时按协议异常报错
func TestProgramClientNormalizeTagsItemsMismatch(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: newNormalizeTagsResp([]string{"话剧"})}
	_, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKindGenre, []string{"话剧", "悬疑"})
	if err == nil {
		t.Fatal("返回项数与入参不符应报错")
	}
	if !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("协议异常应映射为不可用，实际 %v", err)
	}
}

// TestProgramClientNormalizeTagsInvalidKind 断言非法维度不发起请求并返回参数错误
func TestProgramClientNormalizeTagsInvalidKind(t *testing.T) {
	fake := &fakeProgramClient{}
	_, err := NewProgramClient(fake).NormalizeTags(context.Background(), enum.TagKind("unknown"), []string{"话剧"})
	if !errors.Is(err, common.ErrInvalidParam) {
		t.Fatalf("非法维度应返回参数错误，实际 %v", err)
	}
	if fake.normalizeTagsReq != nil {
		t.Fatalf("非法维度不应发起请求: %+v", fake.normalizeTagsReq)
	}
}
