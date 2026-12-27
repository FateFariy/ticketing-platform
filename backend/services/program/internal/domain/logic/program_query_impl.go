package logic

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

// ProgramQueryImpl 编排检索过滤、详情组装与余量透传
type ProgramQueryImpl struct {
	repo        adapter.ProgramRepository
	remainStore adapter.SeatRemainStore
	favorite    adapter.FavoriteClient
	now         func() time.Time
}

var _ ProgramLogic = (*ProgramQueryImpl)(nil)

// NewProgramQueryImpl 构造节目查询逻辑；favorite 与 now 为必需依赖，由 cmd/bootstrap 装配保证非 nil
func NewProgramQueryImpl(repo adapter.ProgramRepository, remainStore adapter.SeatRemainStore,
	favorite adapter.FavoriteClient, now func() time.Time) *ProgramQueryImpl {
	return &ProgramQueryImpl{
		repo:        repo,
		remainStore: remainStore,
		favorite:    favorite,
		now:         now,
	}
}

// SearchPrograms 按检索条件与分页取已上架且有未过期场次的节目，并按节目回填票档余量快照
func (s *ProgramQueryImpl) SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*aggregate.Program, int64, error) {
	q.NotBefore = s.now()
	programs, total, err := s.repo.SearchPrograms(ctx, q)
	if err != nil {
		return nil, 0, err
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
		programCategories := categories[program.ID]
		var remains map[int64]int64
		if len(programCategories) > 0 {
			remains, err = s.remainSnapshot(ctx, program, programCategories)
			if err != nil {
				return nil, 0, err
			}
		}
		result = append(result, s.toAggregate(program, shows[program.ID], programCategories, remains))
	}
	return result, total, nil
}

// ListPrograms 入参去重、上限校验后按入参顺序返回未删除节目
func (s *ProgramQueryImpl) ListPrograms(ctx context.Context, programIds []int64) ([]*aggregate.Program, error) {
	ids := utils.Distinct(programIds)
	if len(ids) == 0 {
		return []*aggregate.Program{}, nil
	}

	programs, err := s.repo.ListProgramsByIds(ctx, ids)
	if err != nil {
		return nil, err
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
func (s *ProgramQueryImpl) GetProgramDetail(ctx context.Context, programId, userId int64) (*aggregate.Program, error) {
	program, err := s.repo.SelectProgramById(ctx, programId)
	if err != nil {
		return nil, err
	}
	shows, categories, err := s.loadProjections(ctx, []*entity.Program{program})
	if err != nil {
		return nil, err
	}
	remains, err := s.remainSnapshot(ctx, program, categories[programId])
	if err != nil {
		logx.Errorf("[program] 读取节目 %d 余量快照失败，按 0 返回: %v", programId, err)
	}
	agg := s.toAggregate(program, shows[programId], categories[programId], remains)
	if userId > 0 {
		isFavorite, err := s.favorite.IsFavorite(ctx, userId, programId)
		if err != nil {
			logx.Errorf("[program] 读取节目 %d 用户 %d 收藏状态失败，按未收藏返回: %v", programId, userId, err)
		} else {
			agg.IsFavorite = isFavorite
		}
	}
	return agg, nil
}

// Remain 校验票档归属后返回实时余量；未初始化返回 0
func (s *ProgramQueryImpl) Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error) {
	categories, err := s.repo.ListCategoriesByProgramIds(ctx, []int64{programId})
	if err != nil {
		return 0, err
	}
	if !slices.ContainsFunc(categories[programId], func(c *entity.TicketCategory) bool {
		return c.ID == ticketCategoryId
	}) {
		return 0, errorx.ErrTicketCategoryNotFound
	}

	remain, err := s.remainStore.Remain(ctx, programId, ticketCategoryId)
	if err != nil {
		return 0, err
	}
	if remain < 0 {
		return 0, nil
	}
	return remain, nil
}

// GetProgramTypeTree 返回启用且可归属的类型树
func (s *ProgramQueryImpl) GetProgramTypeTree(ctx context.Context) ([]*entity.ProgramType, error) {
	types, err := s.repo.ListProgramTypes(ctx)
	if err != nil {
		return nil, err
	}

	// 第一轮按父类型 ID 建可见索引：停用节点不入索引，其子节点随之失去挂载点。
	byParent := make(map[int64][]*entity.ProgramType, len(types))
	for _, node := range types {
		if node.Listed != 1 {
			continue
		}
		byParent[node.ParentId] = append(byParent[node.ParentId], node)
	}

	// 第二轮只从可见根向下挂载。凡能被挂载的节点，其父链必然逐级存在且可见；
	// 父链中断的节点没有挂载入口，环内节点也没有可达根，二者自然丢弃，无需额外环检测。
	roots := byParent[0]
	sortTypeNodes(roots)
	result := make([]*entity.ProgramType, 0, len(roots))
	for _, root := range roots {
		mountTypeChildren(root, byParent)
		// 子节点全不可见的根只剩空壳，按契约不返回。
		if len(root.Children) > 0 {
			result = append(result, root)
		}
	}
	return result, nil
}

// loadProjections 按候选节目批量补场次与票档
func (s *ProgramQueryImpl) loadProjections(ctx context.Context, programs []*entity.Program) (
	map[int64][]*entity.ShowTime, map[int64][]*entity.TicketCategory, error,
) {
	ids := utils.Map(programs, func(program *entity.Program) int64 { return program.ID })
	shows, err := s.repo.ListShowTimesByProgramIds(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	categories, err := s.repo.ListCategoriesByProgramIds(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	return shows, categories, nil
}

// remainSnapshot 取详情中的余量快照
func (s *ProgramQueryImpl) remainSnapshot(ctx context.Context, program *entity.Program, categories []*entity.TicketCategory) (map[int64]int64, error) {
	ids := utils.Map(categories, func(category *entity.TicketCategory) int64 { return category.ID })
	batch, err := s.remainStore.RemainBatch(ctx, program.ID, ids)
	if err != nil {
		return nil, err
	}
	beforeSale := program.SaleStartTime.After(s.now())
	totals := utils.MapBy(categories, func(category *entity.TicketCategory) (int64, int64) { return category.ID, category.Total })
	remains := make(map[int64]int64, len(batch))
	for id, remain := range batch {
		total, ok := totals[id]
		switch {
		case beforeSale && ok && remain <= 0 && total > 0:
			remains[id] = total
		case remain < 0:
			remains[id] = 0
		default:
			remains[id] = remain
		}
	}
	return remains, nil
}

// toAggregate 排序场次与票档、附余量快照与价格区间，组装节目聚合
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

	return &aggregate.Program{
		Program:    program,
		ShowTimes:  shows,
		Categories: categories,
		Remains:    remains,
	}
}

// mountTypeChildren 递归挂载子节点，子节点集合始终初始化为空切片，保证叶子节点输出 [] 而非 null
func mountTypeChildren(node *entity.ProgramType, byParent map[int64][]*entity.ProgramType) {
	children := byParent[node.ID]
	sortTypeNodes(children)
	node.Children = make([]*entity.ProgramType, 0, len(children))
	for _, child := range children {
		mountTypeChildren(child, byParent)
		node.Children = append(node.Children, child)
	}
}

// sortTypeNodes 同层排序：Sort 升序，Sort 相同按 ID 升序，保证数据不变时顺序稳定
func sortTypeNodes(nodes []*entity.ProgramType) {
	slices.SortFunc(nodes, func(a, b *entity.ProgramType) int {
		if compared := cmp.Compare(a.Sort, b.Sort); compared != 0 {
			return compared
		}
		return cmp.Compare(a.ID, b.ID)
	})
}
