// Package grpc 实现 program 服务的 gRPC handler：pb ↔ 领域调用编排 + 业务码透传
package grpc

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// ProgramRpcServer 实现 pb.ProgramServer 的四个只读方法
type ProgramRpcServer struct {
	pb.UnimplementedProgramServer

	programLogic logic.ProgramLogic
}

var _ pb.ProgramServer = (*ProgramRpcServer)(nil)

// NewProgramRpcServer 构造 gRPC handler
func NewProgramRpcServer(programLogic logic.ProgramLogic) *ProgramRpcServer {
	return &ProgramRpcServer{programLogic: programLogic}
}

// SearchPrograms 多条件检索已上架节目
func (s *ProgramRpcServer) SearchPrograms(ctx context.Context, req *pb.SearchProgramsReq) (*pb.SearchProgramsResp, error) {
	query, err := vo.NewProgramQuery(&vo.SearchProgramsParams{
		Keyword:  req.GetKeyword(),
		City:     req.GetCity(),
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
	programs := make([]*pb.ProgramSummary, 0, len(summaries))
	for _, agg := range summaries {
		if agg != nil {
			programs = append(programs, toPbSummary(agg))
		}
	}
	return &pb.SearchProgramsResp{Code: 0, Msg: "ok", Programs: programs, Total: total}, nil
}

// ListPrograms 按 ID 批量取回节目
func (s *ProgramRpcServer) ListPrograms(ctx context.Context, req *pb.ListProgramsReq) (*pb.ListProgramsResp, error) {
	summaries, err := s.programLogic.ListPrograms(ctx, req.GetProgramIds())
	if err != nil {
		return listError(err), nil
	}
	programs := make([]*pb.ProgramSummary, 0, len(summaries))
	for _, agg := range summaries {
		if agg != nil {
			programs = append(programs, toPbSummary(agg))
		}
	}
	return &pb.ListProgramsResp{Code: 0, Msg: "ok", Programs: programs}, nil
}

// GetProgramDetail 查询节目详情
func (s *ProgramRpcServer) GetProgramDetail(ctx context.Context, req *pb.GetProgramDetailReq) (*pb.GetProgramDetailResp, error) {
	if req.GetProgramId() <= 0 {
		return detailError(common.ErrInvalidParam), nil
	}
	detail, err := s.programLogic.GetProgramDetail(ctx, req.GetProgramId())
	if err != nil {
		return detailError(err), nil
	}
	return &pb.GetProgramDetailResp{Code: 0, Msg: "ok", Program: toPbDetail(detail)}, nil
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

// biz 把领域错误归一为响应码与文案
func biz(err error) (int32, string) {
	be := common.AsBizError(err)
	return int32(be.Code), be.Msg
}

func searchError(err error) *pb.SearchProgramsResp {
	code, msg := biz(err)
	return &pb.SearchProgramsResp{Code: code, Msg: msg, Programs: []*pb.ProgramSummary{}}
}

func listError(err error) *pb.ListProgramsResp {
	code, msg := biz(err)
	return &pb.ListProgramsResp{Code: code, Msg: msg, Programs: []*pb.ProgramSummary{}}
}

func detailError(err error) *pb.GetProgramDetailResp {
	code, msg := biz(err)
	return &pb.GetProgramDetailResp{Code: code, Msg: msg}
}

func remainError(err error) *pb.RemainResp {
	code, msg := biz(err)
	return &pb.RemainResp{Code: code, Msg: msg}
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
		City:          agg.Program.City,
		Venue:         agg.Program.Venue,
		ArtistNames:   utils.CloneNonNil(agg.Program.Artists),
		Genres:        utils.CloneNonNil(agg.Program.Genres),
		Listed:        agg.Program.Listed,
		SaleStartTime: utils.FormatDateTime(agg.Program.SaleStartTime),
		LimitPerUser:  agg.Program.LimitPerUser,
		ShowTime:      showTime,
		MinPrice:      agg.MinPrice.StringFixed(2),
		ShowTimes:     showTimes,
		Categories:    categories,
	}
}

// toPbDetail 把领域聚合转换为 pb.ProgramDetail
func toPbDetail(agg *aggregate.Program) *pb.ProgramDetail {
	if agg == nil || agg.Program == nil {
		return nil
	}
	pbSummary := toPbSummary(agg)
	return &pb.ProgramDetail{
		ProgramId:     pbSummary.ProgramId,
		Title:         pbSummary.Title,
		Description:   agg.Program.Description,
		City:          pbSummary.City,
		Venue:         pbSummary.Venue,
		ArtistNames:   pbSummary.ArtistNames,
		Genres:        pbSummary.Genres,
		Listed:        pbSummary.Listed,
		SaleStartTime: pbSummary.SaleStartTime,
		LimitPerUser:  pbSummary.LimitPerUser,
		ShowTime:      pbSummary.ShowTime,
		MinPrice:      pbSummary.MinPrice,
		ShowTimes:     pbSummary.ShowTimes,
		Categories:    pbSummary.Categories,
	}
}
