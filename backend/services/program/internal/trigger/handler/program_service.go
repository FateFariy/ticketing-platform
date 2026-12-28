// Package handler 实现 program 服务的 HTTP 业务入口
package handler

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/api"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// ProgramService program 服务的 HTTP 业务实现
type ProgramService struct {
	programLogic logic.ProgramLogic
}

var _ api.HTTPServer = (*ProgramService)(nil)

// NewProgramService 构造 HTTP 业务实现
func NewProgramService(programLogic logic.ProgramLogic) *ProgramService {
	return &ProgramService{programLogic: programLogic}
}

// SearchPrograms 多条件检索已上架节目
func (s *ProgramService) SearchPrograms(ctx context.Context, req *api.SearchProgramsReq) (*api.SearchProgramsResp, error) {
	var cities []string
	if req.City != "" {
		cities = []string{req.City}
	}
	q, err := vo.NewProgramQuery(&vo.SearchProgramsParams{
		Keyword:  req.Keyword,
		Cities:   cities,
		Genres:   req.Genres,
		Venues:   req.Venues,
		Artists:  req.Artists,
		DateFrom: req.DateFrom,
		DateTo:   req.DateTo,
		PriceMin: req.PriceMin,
		PriceMax: req.PriceMax,
		Page:     req.Page,
		PageSize: req.PageSize,
		Sort:     req.Sort,
		SortDir:  req.SortDir,
	})
	if err != nil {
		return nil, err
	}
	summaries, total, err := s.programLogic.SearchPrograms(ctx, q)
	if err != nil {
		return nil, err
	}
	return &api.SearchProgramsResp{Programs: utils.Map(summaries, toSummaryItem), Total: total}, nil
}

// GetProgramDetail 查询节目详情
func (s *ProgramService) GetProgramDetail(ctx context.Context, req *api.GetProgramDetailReq) (*api.GetProgramDetailResp, error) {
	detail, err := s.programLogic.GetProgramDetail(ctx, req.ProgramId, req.UserId)
	if err != nil {
		return nil, err
	}
	return &api.GetProgramDetailResp{
		Program: &api.ProgramDetailItem{
			ProgramSummaryItem: toSummaryItem(detail),
			Description:        detail.Program.Description,
			DetailImageUrls:    detail.Program.DetailImageUrls,
			IsFavorite:         detail.IsFavorite,
		},
	}, nil
}

// Remain 查询票档实时余量
func (s *ProgramService) Remain(ctx context.Context, req *api.RemainReq) (*api.RemainResp, error) {
	remain, err := s.programLogic.Remain(ctx, req.ProgramId, req.TicketCategoryId)
	if err != nil {
		return nil, err
	}
	return &api.RemainResp{Remain: remain}, nil
}

// ListProgramTypes 查询节目类型树
func (s *ProgramService) ListProgramTypes(ctx context.Context) (*api.ListProgramTypesResp, error) {
	types, err := s.programLogic.GetProgramTypeTree(ctx)
	if err != nil {
		return nil, err
	}
	return &api.ListProgramTypesResp{Types: toProgramTypeItems(types)}, nil
}

// toProgramTypeItems 递归转换类型树节点；空集合初始化为空切片，保证叶子节点与空树输出 [] 而非 null
func toProgramTypeItems(nodes []*entity.ProgramType) []*api.ProgramTypeItem {
	items := make([]*api.ProgramTypeItem, 0, len(nodes))
	for _, node := range nodes {
		items = append(items, &api.ProgramTypeItem{
			TypeId:   node.ID,
			ParentId: node.ParentId,
			Name:     node.Name,
			Children: toProgramTypeItems(node.Children),
		})
	}
	return items
}

// toSummaryItem 把领域聚合转换为 HTTP DTO，字符串格式化在此处完成
func toSummaryItem(agg *aggregate.Program) *api.ProgramSummaryItem {
	categories := utils.Map(agg.Categories, func(item *entity.TicketCategory) *api.ProgramCategoryItem {
		return &api.ProgramCategoryItem{
			TicketCategoryId: item.ID,
			Name:             item.Name,
			Price:            item.Price,
			Total:            item.Total,
			Remain:           agg.Remains[item.ID],
			ShowTimeId:       item.ShowTimeId,
		}
	})
	showTimeItems := utils.Map(agg.ShowTimes, func(item *entity.ShowTime) *api.ShowTimeItem {
		return &api.ShowTimeItem{
			ShowTimeId: item.ID,
			ShowTime:   utils.FormatDateTime(item.ShowTime),
		}
	})
	showTime := ""
	if len(agg.ShowTimes) > 0 {
		showTime = utils.FormatDateTime(agg.ShowTimes[0].ShowTime)
	}
	return &api.ProgramSummaryItem{
		ProgramId:     agg.Program.ID,
		Title:         agg.Program.Title,
		City:          agg.Program.City,
		Venue:         agg.Program.Venue,
		Artists:       agg.Program.Artists,
		Genres:        agg.Program.Genres,
		Listed:        agg.Program.Listed,
		SaleStartTime: utils.FormatDateTime(agg.Program.SaleStartTime),
		LimitPerUser:  agg.Program.LimitPerUser,
		ShowTime:      showTime,
		ImageUrl:      agg.Program.ImageUrl,
		MinPrice:      agg.Program.MinPrice,
		MaxPrice:      agg.Program.MaxPrice,
		ShowTimes:     showTimeItems,
		Categories:    categories,
	}
}
