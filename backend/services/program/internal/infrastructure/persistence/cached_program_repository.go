// Package persistence 实现 program 域仓储端口
package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

const (
	programInfoKeyTemplate       = "program:info:%d"       // 节目信息缓存 key，占 1 个整数
	programShowsKeyTemplate      = "program:shows:%d"      // 节目场次列表缓存 key，占 1 个整数
	programCategoriesKeyTemplate = "program:categories:%d" // 节目票档列表缓存 key，占 1 个整数
	programTypesKey              = "program:types"         // 节目类型全量节点缓存 key，单 key 整表缓存
)

// CachedProgramRepository 内嵌 GORM 仓储，给详情链路的静态信息加缓存
type CachedProgramRepository struct {
	*programRepositoryImpl
	cache     *cache.Client
	typeCache *cache.Client
}

var _ adapter.ProgramRepository = (*CachedProgramRepository)(nil)

// NewCachedProgramRepository 构造带缓存的节目仓储
func NewCachedProgramRepository(tx *infra.TxManager, programCache, typeCache *cache.Client) *CachedProgramRepository {
	return &CachedProgramRepository{
		programRepositoryImpl: newProgramRepository(tx),
		cache:                 programCache,
		typeCache:             typeCache,
	}
}

// SelectProgramById 节目详情单行：缓存，负缓存生效
func (c *CachedProgramRepository) SelectProgramById(ctx context.Context, programId int64) (*entity.Program, error) {
	var program entity.Program
	key := fmt.Sprintf(programInfoKeyTemplate, programId)

	err := c.cache.TakeCtx(ctx, &program, key, func(val any) error {
		p, err := c.programRepositoryImpl.SelectProgramById(ctx, programId)
		if err != nil {
			// 把领域哨兵转为组件哨兵，让 go-zero 写负缓存
			if errors.Is(err, errorx.ErrProgramNotFound) {
				return cache.ErrNotFound
			}
			return err
		}
		*val.(*entity.Program) = *p
		return nil
	})
	if err != nil {
		// 命中负缓存占位符 → 转回领域哨兵给调用方
		if c.cache.IsNotFound(err) {
			return nil, fmt.Errorf("查询节目 %d: %w", programId, errorx.ErrProgramNotFound)
		}
		return nil, err
	}
	return &program, nil
}

// ListShowTimesByProgramIds 仅单 ID 查询缓存，批量或空入参直连
func (c *CachedProgramRepository) ListShowTimesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.ShowTime, error) {
	if len(programIds) == 0 {
		return c.programRepositoryImpl.ListShowTimesByProgramIds(ctx, programIds)
	}
	if len(programIds) > 1 {
		return c.programRepositoryImpl.ListShowTimesByProgramIds(ctx, programIds)
	}

	programId := programIds[0]
	var bucket []*entity.ShowTime
	key := fmt.Sprintf(programShowsKeyTemplate, programId)

	if err := c.cache.TakeCtx(ctx, &bucket, key, func(val any) error {
		m, err := c.programRepositoryImpl.ListShowTimesByProgramIds(ctx, []int64{programId})
		if err != nil {
			return err
		}
		*val.(*[]*entity.ShowTime) = m[programId]
		return nil
	}); err != nil {
		return nil, err
	}

	return map[int64][]*entity.ShowTime{programId: bucket}, nil
}

// ListCategoriesByProgramIds 仅单 ID 查询缓存，批量或空入参直连
func (c *CachedProgramRepository) ListCategoriesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.TicketCategory, error) {
	if len(programIds) == 0 {
		return c.programRepositoryImpl.ListCategoriesByProgramIds(ctx, programIds)
	}
	if len(programIds) > 1 {
		return c.programRepositoryImpl.ListCategoriesByProgramIds(ctx, programIds)
	}

	programId := programIds[0]
	var bucket []*entity.TicketCategory
	key := fmt.Sprintf(programCategoriesKeyTemplate, programId)

	if err := c.cache.TakeCtx(ctx, &bucket, key, func(val any) error {
		m, err := c.programRepositoryImpl.ListCategoriesByProgramIds(ctx, []int64{programId})
		if err != nil {
			return err
		}
		*val.(*[]*entity.TicketCategory) = m[programId]
		return nil
	}); err != nil {
		return nil, err
	}

	return map[int64][]*entity.TicketCategory{programId: bucket}, nil
}

// ListProgramTypes 全量类型节点整表缓存：空集合按普通结果缓存，缓存故障时回源
func (c *CachedProgramRepository) ListProgramTypes(ctx context.Context) ([]*entity.ProgramType, error) {
	var nodes []*entity.ProgramType
	err := c.typeCache.TakeCtxWithFallback(ctx, &nodes, programTypesKey, func(val any) error {
		loaded, err := c.programRepositoryImpl.ListProgramTypes(ctx)
		if err != nil {
			return err
		}
		*val.(*[]*entity.ProgramType) = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return nodes, nil
}
