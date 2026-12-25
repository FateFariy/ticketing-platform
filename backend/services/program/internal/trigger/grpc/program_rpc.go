// Package grpc 实现 program 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// ProgramRpcServer 实现 pb.ProgramServer：只读查询与座位库存写能力
type ProgramRpcServer struct {
	pb.UnimplementedProgramServer

	programLogic  logic.ProgramLogic       // 节目能力
	seatLogic     logic.SeatInventoryLogic // 座位库存写能力
	tagNormalizer logic.TagNormalizer      // 标签归一能力
}

var _ pb.ProgramServer = (*ProgramRpcServer)(nil)

// NewProgramRpcServer 构造 gRPC handler
func NewProgramRpcServer(programLogic logic.ProgramLogic, seatLogic logic.SeatInventoryLogic,
	tagNormalizer logic.TagNormalizer) *ProgramRpcServer {
	return &ProgramRpcServer{programLogic: programLogic, seatLogic: seatLogic, tagNormalizer: tagNormalizer}
}

// SearchPrograms 多条件检索已上架节目
func (s *ProgramRpcServer) SearchPrograms(ctx context.Context, req *pb.SearchProgramsReq) (*pb.SearchProgramsResp, error) {
	query, err := vo.NewProgramQuery(&vo.SearchProgramsParams{
		Keyword:  req.GetKeyword(),
		Cities:   req.GetCities(),
		Genres:   req.GetGenres(),
		Venues:   req.GetVenues(),
		Artists:  req.GetArtists(),
		DateFrom: req.GetDateFrom(),
		DateTo:   req.GetDateTo(),
		PriceMin: req.GetPriceMin(),
		PriceMax: req.GetPriceMax(),
		Page:     int(req.GetPage()),
		PageSize: int(req.GetPageSize()),
	})
	if err != nil {
		return searchError(err), nil
	}

	summaries, total, err := s.programLogic.SearchPrograms(ctx, query)
	if err != nil {
		return searchError(err), nil
	}
	return &pb.SearchProgramsResp{Code: 0, Msg: "ok", Programs: utils.Map(summaries, toPbSummary), Total: total}, nil
}

// ListPrograms 按 ID 批量取回节目
func (s *ProgramRpcServer) ListPrograms(ctx context.Context, req *pb.ListProgramsReq) (*pb.ListProgramsResp, error) {
	summaries, err := s.programLogic.ListPrograms(ctx, req.GetProgramIds())
	if err != nil {
		return listError(err), nil
	}
	programs := make([]*pb.ProgramSummary, 0, len(summaries))
	for _, agg := range summaries {
		summary := toPbSummary(agg)
		// 批量取回只服务收藏与历史补齐，不搬运简介大文本
		summary.Description = ""
		programs = append(programs, summary)
	}
	return &pb.ListProgramsResp{Code: 0, Msg: "ok", Programs: programs}, nil
}

// GetProgramDetail 查询节目详情
func (s *ProgramRpcServer) GetProgramDetail(ctx context.Context, req *pb.GetProgramDetailReq) (*pb.GetProgramDetailResp, error) {
	if req.GetProgramId() <= 0 {
		return detailError(common.ErrInvalidParam), nil
	}
	detail, err := s.programLogic.GetProgramDetail(ctx, req.GetProgramId(), 0)
	if err != nil {
		return detailError(err), nil
	}
	return &pb.GetProgramDetailResp{Code: 0, Msg: "ok", Program: toPbDetail(detail)}, nil
}

// NormalizeTags 一次请求按维度批量归一；单组不合法只写该组 error，整批仍成功
func (s *ProgramRpcServer) NormalizeTags(ctx context.Context, req *pb.NormalizeTagsReq) (*pb.NormalizeTagsResp, error) {
	reqItems := req.GetItems()
	results := make([]*pb.NormalizeTagResult, 0, len(reqItems))
	items := make([]*vo.TagNormalizeItem, 0, len(reqItems))
	seen := make(map[pb.TagDimension]bool, len(reqItems))
	for _, reqItem := range reqItems {
		dimension, ok := tagDimensions[reqItem.GetDimension()]
		if !ok || seen[reqItem.GetDimension()] || len(reqItem.GetValues()) == 0 {
			results = append(results, &pb.NormalizeTagResult{
				Dimension: reqItem.GetDimension(),
				Error:     common.ErrInvalidParam.Msg,
			})
			continue
		}
		seen[reqItem.GetDimension()] = true
		items = append(items, &vo.TagNormalizeItem{Dimension: dimension, Values: reqItem.GetValues()})
	}
	if len(items) == 0 {
		return &pb.NormalizeTagsResp{Code: 0, Msg: "ok", Results: results}, nil
	}
	normalized, err := s.tagNormalizer.NormalizeTags(ctx, items)
	if err != nil {
		return normalizeTagsError(err), nil
	}
	for _, item := range normalized {
		result := &pb.NormalizeTagResult{Dimension: pbTagDimensions[item.Dimension]}
		if item.Err != "" {
			result.Error = item.Err
		} else {
			result.Items = utils.Map(item.Candidates, func(candidates []string) *pb.NormalizeTagCandidates {
				return &pb.NormalizeTagCandidates{Candidates: utils.CloneNonNil(candidates)}
			})
		}
		results = append(results, result)
	}
	return &pb.NormalizeTagsResp{Code: 0, Msg: "ok", Results: results}, nil
}

// tagDimensions pb 标签维度到领域维度的映射
var tagDimensions = map[pb.TagDimension]enum.TagDimension{
	pb.TagDimension_TAG_DIMENSION_GENRE:  enum.TagDimensionGenre,
	pb.TagDimension_TAG_DIMENSION_VENUE:  enum.TagDimensionVenue,
	pb.TagDimension_TAG_DIMENSION_ARTIST: enum.TagDimensionArtist,
	pb.TagDimension_TAG_DIMENSION_CITY:   enum.TagDimensionCity,
}

// pbTagDimensions 领域标签维度到 pb 维度的映射
var pbTagDimensions = map[enum.TagDimension]pb.TagDimension{
	enum.TagDimensionGenre:  pb.TagDimension_TAG_DIMENSION_GENRE,
	enum.TagDimensionVenue:  pb.TagDimension_TAG_DIMENSION_VENUE,
	enum.TagDimensionArtist: pb.TagDimension_TAG_DIMENSION_ARTIST,
	enum.TagDimensionCity:   pb.TagDimension_TAG_DIMENSION_CITY,
}

// Remain 查询票档实时余量
func (s *ProgramRpcServer) Remain(ctx context.Context, req *pb.RemainReq) (*pb.RemainResp, error) {
	if req.GetProgramId() <= 0 || req.GetTicketCategoryId() <= 0 {
		return remainError(common.ErrInvalidParam), nil
	}
	remain, err := s.programLogic.Remain(ctx, req.GetProgramId(), req.GetTicketCategoryId())
	if err != nil {
		return remainError(err), nil
	}
	return &pb.RemainResp{Code: 0, Msg: "ok", Remain: remain}, nil
}

// searchError 把领域错误归一为检索响应
func searchError(err error) *pb.SearchProgramsResp {
	code, msg := common.CodeMsg(err)
	return &pb.SearchProgramsResp{Code: code, Msg: msg}
}

func listError(err error) *pb.ListProgramsResp {
	code, msg := common.CodeMsg(err)
	return &pb.ListProgramsResp{Code: code, Msg: msg}
}

func detailError(err error) *pb.GetProgramDetailResp {
	code, msg := common.CodeMsg(err)
	return &pb.GetProgramDetailResp{Code: code, Msg: msg}
}

func remainError(err error) *pb.RemainResp {
	code, msg := common.CodeMsg(err)
	return &pb.RemainResp{Code: code, Msg: msg}
}

func normalizeTagsError(err error) *pb.NormalizeTagsResp {
	code, msg := common.CodeMsg(err)
	return &pb.NormalizeTagsResp{Code: code, Msg: msg}
}

// toPbSummary 把领域聚合转换为 pb.ProgramSummary，字符串格式化在此处完成
func toPbSummary(agg *aggregate.Program) *pb.ProgramSummary {
	showTimes := make([]*pb.ShowTimeInfo, 0, len(agg.ShowTimes))
	for _, showTime := range agg.ShowTimes {
		showTimes = append(showTimes, &pb.ShowTimeInfo{
			ShowTimeId: showTime.ID,
			ShowTime:   utils.FormatDateTime(showTime.ShowTime),
		})
	}
	categories := make([]*pb.ProgramCategorySummary, 0, len(agg.Categories))
	for _, category := range agg.Categories {
		categories = append(categories, &pb.ProgramCategorySummary{
			TicketCategoryId: category.ID,
			Name:             category.Name,
			Price:            category.Price.StringFixed(2),
			Total:            category.Total,
			Remain:           agg.Remains[category.ID],
			ShowTimeId:       category.ShowTimeId,
		})
	}
	showTime := ""
	if len(agg.ShowTimes) > 0 {
		showTime = utils.FormatDateTime(agg.ShowTimes[0].ShowTime)
	}
	return &pb.ProgramSummary{
		ProgramId:     agg.Program.ID,
		Title:         agg.Program.Title,
		Description:   agg.Program.Description,
		City:          agg.Program.City,
		Venue:         agg.Program.Venue,
		Artists:       utils.CloneNonNil(agg.Program.Artists),
		Genres:        utils.CloneNonNil(agg.Program.Genres),
		Listed:        agg.Program.Listed,
		SaleStartTime: utils.FormatDateTime(agg.Program.SaleStartTime),
		LimitPerUser:  agg.Program.LimitPerUser,
		ShowTime:      showTime,
		ImageUrl:      agg.Program.ImageUrl,
		MinPrice:      agg.Program.MinPrice.StringFixed(2),
		MaxPrice:      agg.Program.MaxPrice.StringFixed(2),
		ShowTimes:     showTimes,
		Categories:    categories,
	}
}

// toPbDetail 把领域聚合转换为 pb.ProgramDetail
func toPbDetail(agg *aggregate.Program) *pb.ProgramDetail {
	pbSummary := toPbSummary(agg)
	return &pb.ProgramDetail{
		ProgramId:     pbSummary.ProgramId,
		Title:         pbSummary.Title,
		Description:   pbSummary.Description,
		City:          pbSummary.City,
		Venue:         pbSummary.Venue,
		Artists:       pbSummary.Artists,
		Genres:        pbSummary.Genres,
		Listed:        pbSummary.Listed,
		SaleStartTime: pbSummary.SaleStartTime,
		LimitPerUser:  pbSummary.LimitPerUser,
		ShowTime:      pbSummary.ShowTime,
		ImageUrl:      pbSummary.ImageUrl,
		MinPrice:      pbSummary.MinPrice,
		MaxPrice:      pbSummary.MaxPrice,
		ShowTimes:     pbSummary.ShowTimes,
		Categories:    pbSummary.Categories,
	}
}
