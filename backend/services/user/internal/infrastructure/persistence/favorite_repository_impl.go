// Package persistence 实现 user 域仓储端口
package persistence

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/persistence/model"
)

// FavoriteRepositoryImpl 基于 GORM 的 FavoriteRepository 实现
type FavoriteRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现收藏关系端口接口
var _ adapter.FavoriteRepository = (*FavoriteRepositoryImpl)(nil)

// NewFavoriteRepository 构造收藏关系仓储
func NewFavoriteRepository(tx *infra.TxManager) *FavoriteRepositoryImpl {
	return &FavoriteRepositoryImpl{TxManager: tx}
}

// InsertFavorite 插入收藏关系；复合主键冲突（MySQL 1062）视为成功，不发起任何列改写
func (r *FavoriteRepositoryImpl) InsertFavorite(ctx context.Context, favorite *entity.Favorite) error {
	row := model.Favorite{UserId: favorite.UserId, ProgramId: favorite.ProgramId}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		if isDuplicateKey(err) {
			return nil
		}
		return fmt.Errorf("插入收藏（用户 %d，节目 %d）: %w", favorite.UserId, favorite.ProgramId, err)
	}
	return nil
}

// DeleteFavorite 物理删除收藏关系；影响 0 行视为成功
func (r *FavoriteRepositoryImpl) DeleteFavorite(ctx context.Context, favorite *entity.Favorite) error {
	result := r.DBWithContext(ctx).
		Where("user_id = ? AND program_id = ?", favorite.UserId, favorite.ProgramId).
		Delete(&model.Favorite{})
	if result.Error != nil {
		return fmt.Errorf("删除收藏（用户 %d，节目 %d）: %w", favorite.UserId, favorite.ProgramId, result.Error)
	}
	return nil
}

// ListFavoriteByUserId 按用户分页列出该页收藏关系，按 created_at DESC, program_id DESC 排序
func (r *FavoriteRepositoryImpl) ListFavoriteByUserId(ctx context.Context, userId int64, page, pageSize int) ([]*entity.Favorite, error) {
	var list []*entity.Favorite
	if err := r.DBWithContext(ctx).Model(&model.Favorite{}).
		Where("user_id = ?", userId).
		Order("created_at DESC, program_id DESC").
		Scopes(utils.Paginate(page, pageSize)).
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询收藏清单（用户 %d）: %w", userId, err)
	}
	return list, nil
}

// CountFavorite 统计该用户的收藏关系总数
func (r *FavoriteRepositoryImpl) CountFavorite(ctx context.Context, userId int64) (int64, error) {
	var total int64
	if err := r.DBWithContext(ctx).Model(&model.Favorite{}).
		Where("user_id = ?", userId).
		Count(&total).Error; err != nil {
		return 0, fmt.Errorf("统计收藏数量（用户 %d）: %w", userId, err)
	}
	return total, nil
}

// CountFavoriteByUserAndProgram 统计给定用户对给定节目的收藏关系数，复合主键下至多为 1
func (r *FavoriteRepositoryImpl) CountFavoriteByUserAndProgram(ctx context.Context, userId, programId int64) (int64, error) {
	var total int64
	if err := r.DBWithContext(ctx).Model(&model.Favorite{}).
		Where("user_id = ? AND program_id = ?", userId, programId).
		Count(&total).Error; err != nil {
		return 0, fmt.Errorf("统计收藏关系（用户 %d，节目 %d）: %w", userId, programId, err)
	}
	return total, nil
}
