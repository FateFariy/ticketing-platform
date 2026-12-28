// Package logic 定义 program 领域逻辑
package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// ProgramLogic 节目只读能力
type ProgramLogic interface {
	// SearchPrograms 按检索条件与分页取已上架节目，返回命中总数
	SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*aggregate.Program, int64, error)

	// ListPrograms 按 ID 批量取回并按入参顺序返回
	ListPrograms(ctx context.Context, programIds []int64) ([]*aggregate.Program, error)

	// GetProgramDetail 组装节目详情；userId > 0 时补齐当前用户收藏状态，失败降级为 false
	GetProgramDetail(ctx context.Context, programId, userId int64) (*aggregate.Program, error)

	// Remain 查询票档实时余量
	Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error)

	// GetProgramTypeTree 返回启用且可归属的类型树
	GetProgramTypeTree(ctx context.Context) ([]*entity.ProgramType, error)
}
