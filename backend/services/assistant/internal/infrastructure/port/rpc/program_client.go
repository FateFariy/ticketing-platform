// Package rpc 提供 assistant 域出站 gRPC 适配
package rpc

import (
	"context"
	"fmt"
	"slices"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// ProgramClientImpl 包装 program 服务的检索与批量取回接口
type ProgramClientImpl struct {
	client pb.ProgramClient
}

var (
	_ adapter.ProgramQueryClient = (*ProgramClientImpl)(nil)
	_ adapter.TagNormalizer      = (*ProgramClientImpl)(nil)
)

// NewProgramClient 构造节目检索客户端
func NewProgramClient(client pb.ProgramClient) *ProgramClientImpl {
	return &ProgramClientImpl{client: client}
}

// NewProgramClientFromConn 从出站连接构造节目检索客户端
func NewProgramClientFromConn(conn *grpc.ClientConn) *ProgramClientImpl {
	return NewProgramClient(pb.NewProgramClient(conn))
}

// SearchPrograms 按规格检索已上架节目，返回余量快照
func (c *ProgramClientImpl) SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	resp, err := c.client.SearchPrograms(ctx, buildSearchReq(q))
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	programs := resp.GetPrograms()
	if q != nil && len(q.ExcludeProgramIds) > 0 {
		programs = slices.DeleteFunc(programs, func(summary *pb.ProgramSummary) bool {
			return slices.Contains(q.ExcludeProgramIds, summary.GetProgramId())
		})
	}
	return toProgramHits(programs)
}

// ListProgramAttributes 按 ID 批量取回可归约的节目属性，入参去重、只含已上架，以节目 ID 为 key
func (c *ProgramClientImpl) ListProgramAttributes(ctx context.Context, programIds []int64) (map[int64]*vo.ProgramHit, error) {
	resp, err := c.client.ListPrograms(ctx, &pb.ListProgramsReq{ProgramIds: utils.Distinct(programIds)})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	hits, err := toProgramHits(resp.GetPrograms())
	if err != nil {
		return nil, err
	}
	byId := make(map[int64]*vo.ProgramHit, len(hits))
	for _, hit := range hits {
		if hit.Listed {
			byId[hit.ProgramId] = hit
		}
	}
	return byId, nil
}

// GetProgramDetail 按 ID 查询节目详情，返回含简介全文与实时余量快照的命中
func (c *ProgramClientImpl) GetProgramDetail(ctx context.Context, programId int64) (*vo.ProgramHit, error) {
	resp, err := c.client.GetProgramDetail(ctx, &pb.GetProgramDetailReq{ProgramId: programId})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	return toProgramDetailHit(resp.GetProgram())
}

// NormalizeTags 多维度一次归一；单项错误只写入该项结果，传输与整体错误上抛
func (c *ProgramClientImpl) NormalizeTags(ctx context.Context, items []*vo.TagNormalizeItem) ([]*vo.TagNormalizeItemResult, error) {
	if len(items) == 0 {
		return nil, nil
	}
	req := &pb.NormalizeTagsReq{Items: make([]*pb.NormalizeTagItem, 0, len(items))}
	out := make([]*vo.TagNormalizeItemResult, 0, len(items))
	for _, item := range items {
		dimension, ok := toPbTagDimension(item.Kind)
		if !ok {
			out = append(out, &vo.TagNormalizeItemResult{
				Kind: item.Kind,
				Err:  fmt.Sprintf("不支持的标签维度: %s", item.Kind),
			})
			continue
		}
		req.Items = append(req.Items, &pb.NormalizeTagItem{Dimension: dimension, Values: item.Values})
	}
	if len(req.Items) == 0 {
		return out, nil
	}
	resp, err := c.client.NormalizeTags(ctx, req)
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	return utils.Map(resp.GetResults(), func(item *pb.NormalizeTagResult) *vo.TagNormalizeItemResult {
		return &vo.TagNormalizeItemResult{
			Kind: fromPbTagDimension(item.GetDimension()),
			Candidates: utils.Map(item.GetItems(), func(candidate *pb.NormalizeTagCandidates) []string {
				return candidate.GetCandidates()
			}),
			Err: item.Error,
		}
	}), nil
}

// toPbTagDimension 把标签维度翻译为 pb 枚举，非法维度返回 false
func toPbTagDimension(kind enum.TagKind) (pb.TagDimension, bool) {
	switch kind {
	case enum.TagKindGenre:
		return pb.TagDimension_TAG_DIMENSION_GENRE, true
	case enum.TagKindVenue:
		return pb.TagDimension_TAG_DIMENSION_VENUE, true
	case enum.TagKindArtist:
		return pb.TagDimension_TAG_DIMENSION_ARTIST, true
	case enum.TagKindCity:
		return pb.TagDimension_TAG_DIMENSION_CITY, true
	default:
		return pb.TagDimension_TAG_DIMENSION_UNSPECIFIED, false
	}
}

// fromPbTagDimension 把 pb 枚举翻译回标签维度，非法枚举返回空维度
func fromPbTagDimension(dimension pb.TagDimension) enum.TagKind {
	switch dimension {
	case pb.TagDimension_TAG_DIMENSION_GENRE:
		return enum.TagKindGenre
	case pb.TagDimension_TAG_DIMENSION_VENUE:
		return enum.TagKindVenue
	case pb.TagDimension_TAG_DIMENSION_ARTIST:
		return enum.TagKindArtist
	case pb.TagDimension_TAG_DIMENSION_CITY:
		return enum.TagKindCity
	default:
		return ""
	}
}

// buildSearchReq 把领域检索规格翻译为 pb 请求，只下推正向标签
func buildSearchReq(q *vo.ProgramQuery) *pb.SearchProgramsReq {
	req := &pb.SearchProgramsReq{}
	if q == nil {
		return req
	}
	req.Keyword = q.Keyword
	req.Cities = q.Cities
	req.Page = int32(q.Page)
	req.PageSize = int32(q.PageSize)
	for _, tag := range q.IncludeTags {
		if tag.Polarity != enum.TagPolarityInclude {
			continue
		}
		value := tag.Match()
		switch tag.Kind {
		case enum.TagKindGenre:
			req.Genres = append(req.Genres, value)
		case enum.TagKindVenue:
			req.Venues = append(req.Venues, value)
		case enum.TagKindArtist:
			req.Artists = append(req.Artists, value)
		}
	}
	if q.DateFrom != nil {
		req.DateFrom = utils.FormatDateOnly(*q.DateFrom)
	}
	if q.DateTo != nil {
		req.DateTo = utils.FormatDateOnly(*q.DateTo)
	}
	if q.PriceMax != nil {
		req.PriceMax = q.PriceMax.String()
	}
	return req
}

// toProgramHits 批量翻译节目摘要，任一字段解析失败即返回错误
func toProgramHits(summaries []*pb.ProgramSummary) ([]*vo.ProgramHit, error) {
	hits := make([]*vo.ProgramHit, 0, len(summaries))
	for _, s := range summaries {
		hit, err := toProgramHit(s)
		if err != nil {
			return nil, err
		}
		hits = append(hits, hit)
	}
	return hits, nil
}

// toProgramHit 把 pb 节目摘要翻译为领域命中，丢弃未消费字段
func toProgramHit(s *pb.ProgramSummary) (*vo.ProgramHit, error) {
	minPrice, err := common.NewFromString(s.GetMinPrice())
	if err != nil {
		return nil, fmt.Errorf("节目 %d 最低价 %q 非法: %w", s.GetProgramId(), s.GetMinPrice(), err)
	}
	saleStartTime, err := utils.ParseDateTime(s.GetSaleStartTime())
	if err != nil {
		return nil, fmt.Errorf("节目 %d 开售时间 %q 非法: %w", s.GetProgramId(), s.GetSaleStartTime(), err)
	}
	categories := make([]*vo.CategoryItem, 0, len(s.GetCategories()))
	for _, c := range s.GetCategories() {
		price, err := common.NewFromString(c.GetPrice())
		if err != nil {
			return nil, fmt.Errorf("票档 %d 单价 %q 非法: %w", c.GetTicketCategoryId(), c.GetPrice(), err)
		}
		categories = append(categories, &vo.CategoryItem{
			CategoryId: c.GetTicketCategoryId(),
			Name:       c.GetName(),
			Price:      &price,
			Total:      int32(c.GetTotal()),
			Remain:     int32(c.GetRemain()),
			ShowTimeId: c.GetShowTimeId(),
		})
	}
	showTimes := make([]*vo.ShowTimeBrief, 0, len(s.GetShowTimes()))
	for _, st := range s.GetShowTimes() {
		showTime, err := utils.ParseDateTime(st.GetShowTime())
		if err != nil {
			return nil, fmt.Errorf("场次 %d 演出时间 %q 非法: %w", st.GetShowTimeId(), st.GetShowTime(), err)
		}
		showTimes = append(showTimes, &vo.ShowTimeBrief{
			ShowTimeId: st.GetShowTimeId(),
			ShowTime:   showTime,
		})
	}
	return &vo.ProgramHit{
		ProgramId:     s.GetProgramId(),
		Name:          s.GetTitle(),
		Description:   s.GetDescription(),
		City:          s.GetCity(),
		Venue:         s.GetVenue(),
		Artists:       s.GetArtists(),
		Genres:        s.GetGenres(),
		Listed:        s.GetListed() == 1,
		ImageUrl:      s.GetImageUrl(),
		MinPrice:      &minPrice,
		SaleStartTime: saleStartTime,
		LimitPerUser:  s.GetLimitPerUser(),
		Categories:    categories,
		ShowTimes:     showTimes,
	}, nil
}

// toProgramDetailHit 把 pb 节目详情翻译为领域命中：详情字段是摘要的超集，复用摘要翻译
func toProgramDetailHit(d *pb.ProgramDetail) (*vo.ProgramHit, error) {
	return toProgramHit(&pb.ProgramSummary{
		ProgramId:     d.GetProgramId(),
		Title:         d.GetTitle(),
		Description:   d.GetDescription(),
		City:          d.GetCity(),
		Venue:         d.GetVenue(),
		Artists:       d.GetArtists(),
		Genres:        d.GetGenres(),
		Listed:        d.GetListed(),
		ImageUrl:      d.GetImageUrl(),
		SaleStartTime: d.GetSaleStartTime(),
		LimitPerUser:  d.GetLimitPerUser(),
		ShowTime:      d.GetShowTime(),
		MinPrice:      d.GetMinPrice(),
		MaxPrice:      d.GetMaxPrice(),
		ShowTimes:     d.GetShowTimes(),
		Categories:    d.GetCategories(),
	})
}
