package logic

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

var zeroPrice = common.RequireFromString("0.00") // 无票档时的最低价

// ProgramQueryImpl 编排检索过滤、详情组装与余量透传
type ProgramQueryImpl struct {
	repo        adapter.ProgramRepository
	remainStore adapter.SeatRemainStore
}

var _ ProgramLogic = (*ProgramQueryImpl)(nil)

// NewProgramQueryImpl 构造节目查询逻辑
func NewProgramQueryImpl(repo adapter.ProgramRepository, remainStore adapter.SeatRemainStore) *ProgramQueryImpl {
	return &ProgramQueryImpl{repo: repo, remainStore: remainStore}
}

// SearchPrograms 按检索条件与分页取已上架节目
func (s *ProgramQueryImpl) SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*aggregate.Program, int64, error) {
	programs, total, err := s.repo.SearchPrograms(ctx, q)
	if err != nil {
		return nil, 0, fmt.Errorf("检索节目: %w", err)
	}
	if len(programs) == 0 {
		return []*aggregate.Program{}, total, nil
	}

	shows, categories, err := s.loadProjections(ctx, programs)
	if err != nil {
		return nil, 0, err
	}

	result := make([]*aggregate.Program, 0, len(programs))
	for _, program := range programs {
		result = append(result, s.toAggregate(program, shows[program.ID], categories[program.ID], nil))
	}
	return result, total, nil
}

// ListPrograms 入参去重、上限校验后按入参顺序返回未删除节目
func (s *ProgramQueryImpl) ListPrograms(ctx context.Context, programIds []int64) ([]*aggregate.Program, error) {
	ids := utils.Distinct(programIds, func(id int64) int64 { return id })
	if len(ids) == 0 {
		return []*aggregate.Program{}, nil
	}

	programs, err := s.repo.ListProgramsByIds(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("按 ID 批量取回节目: %w", err)
	}
	shows, categories, err := s.loadProjections(ctx, programs)
	if err != nil {
		return nil, err
	}

	byId := utils.MapBy(programs, func(program *entity.Program) (int64, *entity.Program) { return program.ID, program })
	result := make([]*aggregate.Program, 0, len(ids))
	for _, id := range ids {
		if program, ok := byId[id]; ok {
			result = append(result, s.toAggregate(program, shows[id], categories[id], nil))
		}
	}
	return result, nil
}

// GetProgramDetail 组装节目详情；下架节目仍可见，已删除节目返回 3001
func (s *ProgramQueryImpl) GetProgramDetail(ctx context.Context, programId int64) (*aggregate.Program, error) {
	program, err := s.repo.SelectProgramById(ctx, programId)
	if err != nil {
		return nil, err
	}
	if program == nil {
		return nil, errorx.ErrProgramNotFound
	}

	shows, categories, err := s.loadProjections(ctx, []*entity.Program{program})
	if err != nil {
		return nil, err
	}
	remains, err := s.remainSnapshot(ctx, programId, categories[programId])
	if err != nil {
		logx.Errorf("[program] 读取节目 %d 余量快照失败，按 0 返回: %v", programId, err)
	}
	return s.toAggregate(program, shows[programId], categories[programId], remains), nil
}

// Remain 校验票档归属后返回实时余量；未初始化返回 0
func (s *ProgramQueryImpl) Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error) {
	categories, err := s.repo.ListCategoriesByProgramIds(ctx, []int64{programId})
	if err != nil {
		return 0, fmt.Errorf("查询节目 %d 票档: %w", programId, err)
	}
	if !slices.ContainsFunc(categories[programId], func(c *entity.TicketCategory) bool {
		return c.ID == ticketCategoryId
	}) {
		return 0, errorx.ErrTicketCategoryNotFound
	}

	remain, err := s.remainStore.Remain(ctx, programId, ticketCategoryId)
	if err != nil {
		return 0, fmt.Errorf("查询票档 %d 余量: %w", ticketCategoryId, err)
	}
	if remain < 0 {
		return 0, nil
	}
	return remain, nil
}

// loadProjections 按候选节目批量补场次与票档
func (s *ProgramQueryImpl) loadProjections(ctx context.Context, programs []*entity.Program) (
	map[int64][]*entity.ShowTime, map[int64][]*entity.TicketCategory, error,
) {
	ids := utils.Map(programs, func(program *entity.Program) int64 { return program.ID })
	shows, err := s.repo.ListShowTimesByProgramIds(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("批量查询场次: %w", err)
	}
	categories, err := s.repo.ListCategoriesByProgramIds(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("批量查询票档: %w", err)
	}
	return shows, categories, nil
}

// remainSnapshot 取详情中的余量快照
func (s *ProgramQueryImpl) remainSnapshot(ctx context.Context, programId int64,
	categories []*entity.TicketCategory) (map[int64]int64, error) {
	ids := utils.Map(categories, func(category *entity.TicketCategory) int64 { return category.ID })
	return s.remainStore.RemainBatch(ctx, programId, ids)
}

// toAggregate 排序场次与票档、计算最低价并附余量快照，组装节目聚合
func (s *ProgramQueryImpl) toAggregate(program *entity.Program, rawShows []*entity.ShowTime,
	rawCategories []*entity.TicketCategory, remains map[int64]int64) *aggregate.Program {
	shows := slices.Clone(rawShows)
	slices.SortFunc(shows, func(a, b *entity.ShowTime) int { return a.ShowTime.Compare(b.ShowTime) })

	categories := slices.Clone(rawCategories)
	slices.SortFunc(categories, func(a, b *entity.TicketCategory) int {
		if compared := a.Price.Compare(b.Price); compared != 0 {
			return compared
		}
		return cmp.Compare(a.ID, b.ID)
	})

	minPrice := zeroPrice
	if len(categories) > 0 {
		minPrice = categories[0].Price
	}
	return &aggregate.Program{
		Program:    program,
		ShowTimes:  shows,
		Categories: categories,
		Remains:    remains,
		MinPrice:   minPrice,
	}
}
