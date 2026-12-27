// Package persistence 实现 program 域仓储端口
package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/persistence/model"
)

var (
	programColumns = []string{
		"id", "title", "city", "venue", "genres", "artists",
		"listed", "sale_start_time", "limit_per_user", "image_url", "min_price", "max_price",
	}
)

const (
	// defaultProgramOrderBy 保持变更前的固定排序，未传排序参数时结果顺序
	defaultProgramOrderBy = "sale_start_time DESC, id DESC"
	// earliestShowTimeExpr 取未删除场次的最早时间，与响应 showTime 同源；走关联子查询可复用 program_show 的
	// (program_id, show_time) 索引，且不像 JOIN + GROUP BY 那样改变 Count 与 programColumns 的投影语义
	earliestShowTimeExpr = "(SELECT MIN(program_show.show_time) FROM program_show WHERE program_show.program_id = program.id AND program_show.deleted = 0)"
)

// programRepositoryImpl 基于 GORM 的 ProgramRepository 实现
type programRepositoryImpl struct {
	*infra.TxManager
}

var _ adapter.ProgramRepository = (*programRepositoryImpl)(nil)

// newProgramRepository 构造基于 GORM 的节目仓储
func newProgramRepository(tx *infra.TxManager) *programRepositoryImpl {
	return &programRepositoryImpl{TxManager: tx}
}

// SearchPrograms 按检索条件与分页取已上架节目，并返回命中总数
func (r *programRepositoryImpl) SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*entity.Program, int64, error) {
	applyFilters := func(db *gorm.DB, showIds []int64) *gorm.DB {
		db = db.Where("listed = 1")
		if q.Keyword != "" {
			pattern := likePattern(q.Keyword)
			db = db.Where("(title LIKE ? OR description LIKE ? OR CAST(artists AS CHAR) LIKE ? OR CAST(genres AS CHAR) LIKE ?)",
				pattern, pattern, pattern, pattern)
		}
		if len(q.Cities) > 0 {
			db = db.Where("city IN ?", q.Cities)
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
		if q.PriceMin != nil {
			db = db.Where("min_price >= ?", *q.PriceMin)
		}
		if q.PriceMax != nil {
			db = db.Where("min_price <= ?", *q.PriceMax)
		}
		return db
	}

	showIds, err := r.matchProgramIdsByShow(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	if (!q.NotBefore.IsZero() || !q.DateFrom.IsZero() || !q.DateTo.IsZero()) && len(showIds) == 0 {
		return []*entity.Program{}, 0, nil
	}

	var total int64
	if err = applyFilters(r.DBWithContext(ctx).Model(&model.Program{}), showIds).
		Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计节目总数: %w", err)
	}

	orderBy := defaultProgramOrderBy
	switch q.Sort {
	case enum.ProgramSortTime:
		orderBy = earliestShowTimeExpr + " " + strings.ToUpper(string(q.SortDir)) + ", id DESC"
	case enum.ProgramSortPrice:
		orderBy = "min_price " + strings.ToUpper(string(q.SortDir)) + ", id DESC"
	}

	var programs []*entity.Program
	if err = applyFilters(r.DBWithContext(ctx).Model(&model.Program{}).
		Select(programColumns), showIds).
		Order(orderBy).
		Scopes(utils.Paginate(q.Page, q.PageSize)).
		Find(&programs).Error; err != nil {
		return nil, 0, fmt.Errorf("检索节目: %w", err)
	}
	return programs, total, nil
}

// matchProgramIdsByShow 反查存在未过期场次的节目 ID，下界取注入时钟与显式 dateFrom 的较大值
func (r *programRepositoryImpl) matchProgramIdsByShow(ctx context.Context, q *vo.ProgramQuery) ([]int64, error) {
	if q.NotBefore.IsZero() && q.DateFrom.IsZero() && q.DateTo.IsZero() {
		return nil, nil
	}
	lower := q.NotBefore
	if !q.DateFrom.IsZero() && (lower.IsZero() || q.DateFrom.After(lower)) {
		lower = q.DateFrom
	}
	sub := r.DBWithContext(ctx).Model(&model.ProgramShow{})
	if !lower.IsZero() {
		sub = sub.Where("show_time >= ?", lower)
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

// ListProgramsByIds 按 ID 批量取回；空入参不发 SQL，且不按 listed 过滤
func (r *programRepositoryImpl) ListProgramsByIds(ctx context.Context, programIds []int64) ([]*entity.Program, error) {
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
func (r *programRepositoryImpl) SelectProgramById(ctx context.Context, programId int64) (*entity.Program, error) {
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
func (r *programRepositoryImpl) ListShowTimesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.ShowTime, error) {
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
func (r *programRepositoryImpl) ListCategoriesByProgramIds(ctx context.Context, programIds []int64) (map[int64][]*entity.TicketCategory, error) {
	if len(programIds) == 0 {
		return map[int64][]*entity.TicketCategory{}, nil
	}
	var categories []*entity.TicketCategory
	if err := r.DBWithContext(ctx).Model(&model.TicketCategory{}).
		Where("program_id IN ?", programIds).
		Find(&categories).Error; err != nil {
		return nil, fmt.Errorf("查询节目 %v 票档: %w", programIds, err)
	}
	return utils.GroupBy(categories, func(c *entity.TicketCategory) (int64, *entity.TicketCategory) {
		return c.ProgramId, c
	}), nil
}

// ListSeatsByProgramId 返回节目下全部未删除座位，供库存初始化使用
func (r *programRepositoryImpl) ListSeatsByProgramId(ctx context.Context, programId int64) ([]*entity.Seat, error) {
	var seats []*entity.Seat
	if err := r.DBWithContext(ctx).Model(&model.Seat{}).
		Where("program_id = ?", programId).
		Find(&seats).Error; err != nil {
		return nil, fmt.Errorf("查询节目 %d 座位: %w", programId, err)
	}
	return seats, nil
}

// ListProgramTypes 返回全部未删除的类型节点，不按 listed 过滤也不排序
func (r *programRepositoryImpl) ListProgramTypes(ctx context.Context) ([]*entity.ProgramType, error) {
	var nodes []*entity.ProgramType
	if err := r.DBWithContext(ctx).Model(&model.ProgramType{}).
		Find(&nodes).Error; err != nil {
		return nil, fmt.Errorf("查询节目类型: %w", err)
	}
	return nodes, nil
}

// ListProgramIdsBySaleWindow 按开售时间窗口枚举全部未删除节目 ID
func (r *programRepositoryImpl) ListProgramIdsBySaleWindow(ctx context.Context, from, to time.Time) ([]int64, error) {
	var ids []int64
	if err := r.DBWithContext(ctx).Model(&model.Program{}).
		Where("sale_start_time >= ? AND sale_start_time <= ?", from, to).
		Pluck("id", &ids).Error; err != nil {
		return nil, fmt.Errorf("按开售时间窗口枚举节目 ID: %w", err)
	}
	return ids, nil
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
