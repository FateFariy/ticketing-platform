// Package persistence 实现 user 域仓储端口
package persistence

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/persistence/model"
)

// 收藏清单的有界取值，由仓储在分页前收敛
const (
	defaultWishlistLimit = 20 // 未提供 limit 时取 20
	maxWishlistLimit     = 50 // limit 上限
)

// WishlistRepositoryImpl 基于 GORM 的 WishlistRepository 实现
type WishlistRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现收藏关系端口接口
var _ adapter.WishlistRepository = (*WishlistRepositoryImpl)(nil)

// NewWishlistRepository 构造收藏关系仓储
func NewWishlistRepository(db *gorm.DB) *WishlistRepositoryImpl {
	return &WishlistRepositoryImpl{TxManager: infra.NewTxManager(db)}
}

// InsertWishlist 插入收藏关系；复合主键冲突（MySQL 1062）视为成功，不发起任何列改写
func (r *WishlistRepositoryImpl) InsertWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	row := model.Wishlist{UserId: wishlist.UserId, ProgramId: wishlist.ProgramId}
	if err := r.DBWithContext(ctx).Create(&row).Error; err != nil {
		if isDuplicateKey(err) {
			return nil
		}
		return fmt.Errorf("插入收藏（用户 %d，节目 %d）: %w", wishlist.UserId, wishlist.ProgramId, err)
	}
	return nil
}

// DeleteWishlist 物理删除收藏关系；影响 0 行视为成功
func (r *WishlistRepositoryImpl) DeleteWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	result := r.DBWithContext(ctx).
		Where("user_id = ? AND program_id = ?", wishlist.UserId, wishlist.ProgramId).
		Delete(&model.Wishlist{})
	if result.Error != nil {
		return fmt.Errorf("删除收藏（用户 %d，节目 %d）: %w", wishlist.UserId, wishlist.ProgramId, result.Error)
	}
	return nil
}

// ListWishlistByUserId 按用户列出收藏关系，按 created_at DESC, program_id DESC 排序并受 limit 封顶
func (r *WishlistRepositoryImpl) ListWishlistByUserId(ctx context.Context, userId int64, limit int) ([]*entity.Wishlist, error) {
	if limit <= 0 {
		limit = defaultWishlistLimit
	}
	pageSize := utils.Clamp(limit, 1, maxWishlistLimit)

	var list []*entity.Wishlist
	if err := r.DBWithContext(ctx).Model(&model.Wishlist{}).
		Select("user_id", "program_id").
		Where("user_id = ?", userId).
		Order("created_at DESC, program_id DESC").
		Scopes(utils.Paginate(1, pageSize)).
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("查询收藏清单（用户 %d）: %w", userId, err)
	}
	return list, nil
}
