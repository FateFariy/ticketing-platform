// Package adapter 定义 program 领域端口
package adapter

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// ProgramRepository 节目只读仓储端口
type ProgramRepository interface {
	// SearchPrograms 按检索条件与分页取已上架节目，返回命中总数
	SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*entity.Program, int64, error)

	// ListProgramsByIds 按 ID 批量取回，不按下架状态过滤
	ListProgramsByIds(ctx context.Context, programIds []int64) ([]*entity.Program, error)

	// SelectProgramById 取单个节目；不存在返回 ErrProgramNotFound
	SelectProgramById(ctx context.Context, programId int64) (*entity.Program, error)

	// ListShowTimesByProgramIds 按节目 ID 分组返回场次
	ListShowTimesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.ShowTime, error)

	// ListCategoriesByProgramIds 按节目 ID 分组返回票档
	ListCategoriesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.TicketCategory, error)

	// ListSeatsByProgramId 返回节目下全部座位静态属性，供库存初始化使用
	ListSeatsByProgramId(ctx context.Context, programId int64) ([]*entity.Seat, error)

	// ListProgramTypes 返回全部未删除的类型节点，可见性与层级组装由领域层负责
	ListProgramTypes(ctx context.Context) ([]*entity.ProgramType, error)

	// ListProgramIdsBySaleWindow 按开售时间窗口枚举全部未删除节目 ID
	ListProgramIdsBySaleWindow(ctx context.Context, from, to time.Time) ([]int64, error)
}
