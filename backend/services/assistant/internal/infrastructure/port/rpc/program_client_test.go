package rpc

import (
	"context"
	"errors"
	"reflect"
	"slices"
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

func (f *fakeProgramClient) GetLockResult(context.Context, *pb.GetLockResultReq, ...grpc.CallOption) (*pb.GetLockResultResp, error) {
	return nil, nil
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
		Cities:   []string{"上海", "苏州"},
		DateFrom: &from,
		DateTo:   &to,
		PriceMax: &priceMax,
		IncludeTags: []*vo.TagCondition{
			// 原话与内部匹配值不一致时按匹配值下推
			{TagFilter: vo.TagFilter{Kind: enum.TagKindGenre, Value: "话剧剧", Polarity: enum.TagPolarityInclude}, MatchValue: "话剧"},
			{TagFilter: vo.TagFilter{Kind: enum.TagKindVenue, Value: "上剧场", Polarity: enum.TagPolarityInclude}},
			{TagFilter: vo.TagFilter{Kind: enum.TagKindArtist, Value: "赖声川", Polarity: enum.TagPolarityInclude}},
			{TagFilter: vo.TagFilter{Kind: enum.TagKindGenre, Value: "喜剧", Polarity: enum.TagPolarityExclude}},
		},
		Page:     2,
		PageSize: 20,
	}

	if _, err := client.SearchPrograms(context.Background(), q); err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	req := fake.searchReq
	if req.GetKeyword() != "桃花源" || !slices.Equal(req.GetCities(), []string{"上海", "苏州"}) ||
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

// TestProgramClientSearchProgramsExcludeProgramIds 断言检索响应按排除 ID 在适配器侧过滤
func TestProgramClientSearchProgramsExcludeProgramIds(t *testing.T) {
	excluded := newTestProgramHit()
	excluded.ProgramId = 34
	kept := newTestProgramHit()
	kept.ProgramId = 35
	fake := &fakeProgramClient{searchResp: &pb.SearchProgramsResp{
		Code:     0,
		Programs: []*pb.ProgramSummary{excluded, kept},
	}}
	hits, err := NewProgramClient(fake).SearchPrograms(context.Background(),
		&vo.ProgramQuery{ExcludeProgramIds: []int64{34}})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(hits) != 1 || hits[0].ProgramId != 35 {
		t.Fatalf("应过滤排除节目并保留其余命中: %+v", hits)
	}
}

// TestProgramClientListProgramAttributesMapping 断言入参去重、未上架剔除与按 ID 索引的映射
func TestProgramClientListProgramAttributesMapping(t *testing.T) {
	unlisted := newTestProgramHit()
	unlisted.ProgramId = 35
	unlisted.Listed = 0
	fake := &fakeProgramClient{listResp: &pb.ListProgramsResp{Programs: []*pb.ProgramSummary{newTestProgramHit(), unlisted}}}
	byId, err := NewProgramClient(fake).ListProgramAttributes(context.Background(), []int64{34, 34, 35})
	if err != nil {
		t.Fatalf("批量取回属性失败: %v", err)
	}
	if got := fake.listReq.GetProgramIds(); len(got) != 2 || got[0] != 34 || got[1] != 35 {
		t.Errorf("入参应去重且保序: %+v", fake.listReq)
	}
	if len(byId) != 1 || byId[34] == nil || byId[34].Name != "暗恋桃花源" || len(byId[34].Categories) != 1 {
		t.Errorf("属性映射错误: %+v", byId)
	}
	if _, ok := byId[35]; ok {
		t.Errorf("未上架节目不应进入属性 map: %+v", byId)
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
				_, err = client.ListProgramAttributes(context.Background(), []int64{1})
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
	if _, err := client.ListProgramAttributes(context.Background(), []int64{1}); !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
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

// newNormalizeTagsResult 构造单组成功响应
func newNormalizeTagsResult(dimension pb.TagDimension, candidates ...[]string) *pb.NormalizeTagResult {
	result := &pb.NormalizeTagResult{Dimension: dimension}
	for _, item := range candidates {
		result.Items = append(result.Items, &pb.NormalizeTagCandidates{Candidates: item})
	}
	return result
}

// normalizeTestItem 构造一组归一入参
func normalizeTestItem(kind enum.TagKind, values ...string) *vo.TagNormalizeItem {
	return &vo.TagNormalizeItem{Kind: kind, Values: values}
}

// TestProgramClientNormalizeTagsSingleItem 断言单组归一按维度翻译并取回候选
func TestProgramClientNormalizeTagsSingleItem(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Results: []*pb.NormalizeTagResult{
		newNormalizeTagsResult(pb.TagDimension_TAG_DIMENSION_GENRE, []string{"恐怖", "恐怖片"}),
	}}}
	results, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKindGenre, "恐怖片"),
	})
	if err != nil {
		t.Fatalf("单组归一失败: %v", err)
	}
	if len(results) != 1 || !reflect.DeepEqual(results[0].Candidates, [][]string{{"恐怖", "恐怖片"}}) {
		t.Fatalf("单组候选不符: %+v", results)
	}
	req := fake.normalizeTagsReq
	if len(req.GetItems()) != 1 || req.GetItems()[0].GetDimension() != pb.TagDimension_TAG_DIMENSION_GENRE {
		t.Fatalf("维度应翻译为 GENRE: %+v", req.GetItems())
	}
	if !reflect.DeepEqual(req.GetItems()[0].GetValues(), []string{"恐怖片"}) {
		t.Fatalf("入参不符: %v", req.GetItems()[0].GetValues())
	}
}

// TestProgramClientNormalizeTagsMultipleItems 断言多维度一次请求并按组顺序返回
func TestProgramClientNormalizeTagsMultipleItems(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Results: []*pb.NormalizeTagResult{
		newNormalizeTagsResult(pb.TagDimension_TAG_DIMENSION_GENRE, []string{"悬疑"}),
		newNormalizeTagsResult(pb.TagDimension_TAG_DIMENSION_CITY, []string{"上海"}),
	}}}
	results, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKindGenre, "悬疑剧"),
		normalizeTestItem(enum.TagKindCity, "上海市"),
	})
	if err != nil {
		t.Fatalf("多组归一失败: %v", err)
	}
	if len(results) != 2 || results[0].Kind != enum.TagKindGenre || results[1].Kind != enum.TagKindCity {
		t.Fatalf("应按组顺序返回: %+v", results)
	}
	if !reflect.DeepEqual(results[1].Candidates, [][]string{{"上海"}}) {
		t.Fatalf("城市组候选不符: %+v", results[1])
	}
	items := fake.normalizeTagsReq.GetItems()
	if len(items) != 2 || items[1].GetDimension() != pb.TagDimension_TAG_DIMENSION_CITY {
		t.Fatalf("多维度应一次请求: %+v", items)
	}
}

// TestProgramClientNormalizeTagsResponseOrder 断言结果按响应顺序回填
func TestProgramClientNormalizeTagsResponseOrder(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Results: []*pb.NormalizeTagResult{
		newNormalizeTagsResult(pb.TagDimension_TAG_DIMENSION_CITY, []string{"上海"}),
		newNormalizeTagsResult(pb.TagDimension_TAG_DIMENSION_GENRE, []string{"悬疑"}),
	}}}
	results, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKindGenre, "悬疑剧"),
		normalizeTestItem(enum.TagKindCity, "上海市"),
	})
	if err != nil {
		t.Fatalf("多组归一失败: %v", err)
	}
	if len(results) != 2 || results[0].Kind != enum.TagKindCity || results[1].Kind != enum.TagKindGenre {
		t.Fatalf("应按响应顺序回填: %+v", results)
	}
	if !reflect.DeepEqual(results[0].Candidates, [][]string{{"上海"}}) ||
		!reflect.DeepEqual(results[1].Candidates, [][]string{{"悬疑"}}) {
		t.Fatalf("响应对应候选不符: %+v", results)
	}
}

// TestProgramClientNormalizeTagsEmptyItems 断言空入参不发起请求且不报错
func TestProgramClientNormalizeTagsEmptyItems(t *testing.T) {
	fake := &fakeProgramClient{}
	results, err := NewProgramClient(fake).NormalizeTags(context.Background(), nil)
	if err != nil || len(results) != 0 {
		t.Fatalf("空入参应返回空结果: results=%+v err=%v", results, err)
	}
	if fake.normalizeTagsReq != nil {
		t.Fatalf("空入参不应发起请求: %+v", fake.normalizeTagsReq)
	}
}

// TestProgramClientNormalizeTagsBizError 断言整批业务码与消息原样透传
func TestProgramClientNormalizeTagsBizError(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Code: 3203, Msg: "参数错误"}}
	_, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKindGenre, "话剧"),
	})
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) {
		t.Fatalf("应返回业务错误，实际 %v", err)
	}
	if bizErr.Code != 3203 || bizErr.Msg != "参数错误" {
		t.Fatalf("业务错误应原样透传: %+v", bizErr)
	}
}

// TestProgramClientNormalizeTagsTransportError 断言传输错误映射为不可用
func TestProgramClientNormalizeTagsTransportError(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsErr: errors.New("连接被拒绝")}
	_, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKindGenre, "话剧"),
	})
	if !errors.Is(err, common.ErrUnavailable) {
		t.Fatalf("传输错误应映射为不可用，实际 %v", err)
	}
}

// TestProgramClientNormalizeTagsItemErrorIsolated 断言单组业务错误只落到该组结果
func TestProgramClientNormalizeTagsItemErrorIsolated(t *testing.T) {
	fake := &fakeProgramClient{normalizeTagsRes: &pb.NormalizeTagsResp{Results: []*pb.NormalizeTagResult{
		{Dimension: pb.TagDimension_TAG_DIMENSION_GENRE, Error: "归一失败"},
		newNormalizeTagsResult(pb.TagDimension_TAG_DIMENSION_VENUE, []string{"上海大剧院"}),
	}}}
	results, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKindGenre, "话剧"),
		normalizeTestItem(enum.TagKindVenue, "上海大剧院"),
	})
	if err != nil {
		t.Fatalf("组级错误不应让整批报错: %v", err)
	}
	if len(results) != 2 || results[0].Err != "归一失败" {
		t.Fatalf("失败应只落在第一组: %+v", results)
	}
	if results[1].Err != "" || !reflect.DeepEqual(results[1].Candidates, [][]string{{"上海大剧院"}}) {
		t.Fatalf("第二组应不受影响: %+v", results[1])
	}
}

// TestProgramClientNormalizeTagsInvalidKind 断言非法维度只标记该项失败且不发起请求
func TestProgramClientNormalizeTagsInvalidKind(t *testing.T) {
	fake := &fakeProgramClient{}
	results, err := NewProgramClient(fake).NormalizeTags(context.Background(), []*vo.TagNormalizeItem{
		normalizeTestItem(enum.TagKind("unknown"), "话剧"),
	})
	if err != nil {
		t.Fatalf("单项失败不应让整批报错: %v", err)
	}
	if len(results) != 1 || results[0].Err != "不支持的标签维度: unknown" {
		t.Fatalf("非法维度应只标记该项失败: %+v", results)
	}
	if fake.normalizeTagsReq != nil {
		t.Fatalf("非法维度不应发起请求: %+v", fake.normalizeTagsReq)
	}
}
