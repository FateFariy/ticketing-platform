// Package persistence 实现 program 域仓储端口
package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/persistence/model"
)

var (
	programColumns = []string{
		"id", "title", "city", "venue", "genres", "artists",
		"listed", "sale_start_time", "limit_per_user",
	}
)

// ProgramRepositoryImpl 基于 GORM 的 ProgramRepository 实现
type ProgramRepositoryImpl struct {
	*infra.TxManager
}

var _ adapter.ProgramRepository = (*ProgramRepositoryImpl)(nil)

// NewProgramRepository 构造节目仓储
func NewProgramRepository(db *gorm.DB) *ProgramRepositoryImpl {
	return &ProgramRepositoryImpl{TxManager: infra.NewTxManager(db)}
}

// SearchPrograms 按检索条件与分页取已上架节目，并返回命中总数
func (r *ProgramRepositoryImpl) SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*entity.Program, int64, error) {
	applyFilters := func(db *gorm.DB, showIds, priceIds []int64) *gorm.DB {
		db = db.Where("listed = 1")
		if q.Keyword != "" {
			db = db.Where("title LIKE ? OR description LIKE ?", likePattern(q.Keyword), likePattern(q.Keyword))
		}
		if q.City != "" {
			db = db.Where("city = ?", q.City)
		}
		if len(q.Genres) > 0 {
			parts := make([]string, 0, len(q.Genres))
			args := make([]any, 0, len(q.Genres))
			for _, genre := range q.Genres {
				parts = append(parts, "JSON_CONTAINS(genres, JSON_QUOTE(?))")
				args = append(args, genre)
			}
			db = db.Where("("+strings.Join(parts, " OR ")+")", args...)
		}
		if len(q.Venues) > 0 {
			db = applyLikeOr(db, "venue LIKE ?", q.Venues)
		}
		if len(q.Artists) > 0 {
			db = applyLikeOr(db, "CAST(artists AS CHAR) LIKE ?", q.Artists)
		}
		if len(showIds) > 0 {
			db = db.Where("id IN ?", showIds)
		}
		if len(priceIds) > 0 {
			db = db.Where("id IN ?", priceIds)
		}
		return db
	}

	showIds, err := r.matchProgramIdsByShow(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	if (!q.DateFrom.IsZero() || !q.DateTo.IsZero()) && len(showIds) == 0 {
		return []*entity.Program{}, 0, nil
	}
	priceIds, err := r.matchProgramIdsByPrice(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	if (q.PriceMin != nil || q.PriceMax != nil) && len(priceIds) == 0 {
		return []*entity.Program{}, 0, nil
	}

	var total int64
	if err = applyFilters(r.DBWithContext(ctx).Model(&model.Program{}), showIds, priceIds).
		Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计节目总数: %w", err)
	}

	var programs []*entity.Program
	if err = applyFilters(r.DBWithContext(ctx).Model(&model.Program{}).
		Select(programColumns), showIds, priceIds).
		Order("sale_start_time DESC, id DESC").
		Scopes(utils.Paginate(q.Page, q.PageSize)).
		Find(&programs).Error; err != nil {
		return nil, 0, fmt.Errorf("检索节目: %w", err)
	}
	return programs, total, nil
}

// matchProgramIdsByShow 按演出时间窗筛选存在场次的节目 ID
func (r *ProgramRepositoryImpl) matchProgramIdsByShow(ctx context.Context, q *vo.ProgramQuery) ([]int64, error) {
	if q.DateFrom.IsZero() && q.DateTo.IsZero() {
		return nil, nil
	}
	sub := r.DBWithContext(ctx).Model(&model.ProgramShow{})
	if !q.DateFrom.IsZero() {
		sub = sub.Where("show_time >= ?", q.DateFrom)
	}
	if !q.DateTo.IsZero() {
		sub = sub.Where("show_time <= ?", q.DateTo)
	}
	var ids []int64
	if err := sub.Distinct("program_id").Pluck("program_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("按演出时间筛选节目: %w", err)
	}
	return ids, nil
}

// matchProgramIdsByPrice 按价格区间筛选存在票档的节目 ID（去重，自动带软删）
func (r *ProgramRepositoryImpl) matchProgramIdsByPrice(ctx context.Context, q *vo.ProgramQuery) ([]int64, error) {
	if q.PriceMin == nil && q.PriceMax == nil {
		return nil, nil
	}
	sub := r.DBWithContext(ctx).Model(&model.TicketCategory{})
	if q.PriceMin != nil {
		sub = sub.Where("price >= ?", *q.PriceMin)
	}
	if q.PriceMax != nil {
		sub = sub.Where("price <= ?", *q.PriceMax)
	}
	var ids []int64
	if err := sub.Distinct("program_id").Pluck("program_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("按价格区间筛选节目: %w", err)
	}
	return ids, nil
}

// ListProgramsByIds 按 ID 批量取回；空入参不发 SQL，且不按 listed 过滤
func (r *ProgramRepositoryImpl) ListProgramsByIds(ctx context.Context, programIds []int64) ([]*entity.Program, error) {
	if len(programIds) == 0 {
		return []*entity.Program{}, nil
	}
	var programs []*entity.Program
	if err := r.DBWithContext(ctx).Model(&model.Program{}).
		Select(programColumns).
		Where("id IN ?", programIds).
		Find(&programs).Error; err != nil {
		return nil, fmt.Errorf("按 ID 批量查询节目: %w", err)
	}
	return programs, nil
}

// SelectProgramById 取单个节目；不存在返回 ErrProgramNotFound
func (r *ProgramRepositoryImpl) SelectProgramById(ctx context.Context, programId int64) (*entity.Program, error) {
	var program *entity.Program
	err := r.DBWithContext(ctx).Model(&model.Program{}).
		Where("id = ?", programId).
		First(&program).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询节目 %d: %w", programId, errorx.ErrProgramNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("查询节目 %d: %w", programId, err)
	}
	return program, nil
}

// ListShowTimesByProgramIds 按节目 ID 分组返回场次
func (r *ProgramRepositoryImpl) ListShowTimesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.ShowTime, error) {
	if len(programIds) == 0 {
		return map[int64][]*entity.ShowTime{}, nil
	}
	var shows []*entity.ShowTime
	if err := r.DBWithContext(ctx).Model(&model.ProgramShow{}).
		Where("program_id IN ?", programIds).
		Find(&shows).Error; err != nil {
		return nil, fmt.Errorf("查询场次: %w", err)
	}
	return utils.GroupBy(shows, func(s *entity.ShowTime) (int64, *entity.ShowTime) {
		return s.ProgramId, s
	}), nil
}

// ListCategoriesByProgramIds 按节目 ID 分组返回票档
func (r *ProgramRepositoryImpl) ListCategoriesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.TicketCategory, error) {
	if len(programIds) == 0 {
		return map[int64][]*entity.TicketCategory{}, nil
	}
	var categories []*entity.TicketCategory
	if err := r.DBWithContext(ctx).Model(&model.TicketCategory{}).
		Where("program_id IN ?", programIds).
		Find(&categories).Error; err != nil {
		return nil, fmt.Errorf("查询票档: %w", err)
	}
	return utils.GroupBy(categories, func(c *entity.TicketCategory) (int64, *entity.TicketCategory) {
		return c.ProgramId, c
	}), nil
}

// likePattern 生成包含匹配的 LIKE 参数
func likePattern(value string) string {
	return "%" + value + "%"
}

// applyLikeOr 把多值参数展开为 OR 条件
func applyLikeOr(db *gorm.DB, template string, values []string) *gorm.DB {
	parts := make([]string, 0, len(values))
	args := make([]any, 0, len(values))
	for _, value := range values {
		parts = append(parts, template)
		args = append(args, likePattern(value))
	}
	return db.Where("("+strings.Join(parts, " OR ")+")", args...)
}
