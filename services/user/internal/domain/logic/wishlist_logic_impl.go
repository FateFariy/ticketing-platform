package logic

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
)

// WishlistLogicImpl 收藏领域用例实现：幂等写入、按用户隔离、清单有界
type WishlistLogicImpl struct {
	repo adapter.WishlistRepository
}

// 编译期断言：实现收藏角色接口
var _ WishlistLogic = (*WishlistLogicImpl)(nil)

// NewWishlistLogicImpl 构造收藏领域服务；repo 由 cmd/bootstrap 装配注入
func NewWishlistLogicImpl(repo adapter.WishlistRepository) *WishlistLogicImpl {
	return &WishlistLogicImpl{repo: repo}
}

// AddWishlist 添加收藏；重复收藏由仓储按复合主键幂等处理
func (l *WishlistLogicImpl) AddWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	if err := l.repo.InsertWishlist(ctx, wishlist); err != nil {
		return fmt.Errorf("添加收藏（用户 %d，节目 %d）: %w", wishlist.UserId, wishlist.ProgramId, err)
	}
	return nil
}

// DeleteWishlist 取消收藏；关系不存在由仓储幂等处理
func (l *WishlistLogicImpl) DeleteWishlist(ctx context.Context, userId, programId int64) error {
	if err := l.repo.DeleteWishlist(ctx, &entity.Wishlist{UserId: userId, ProgramId: programId}); err != nil {
		return fmt.Errorf("取消收藏（用户 %d，节目 %d）: %w", userId, programId, err)
	}
	return nil
}

// ListWishlist 列出用户名下收藏关系；limit 原样透传，有界取值由仓储在分页前收敛，空结果返回非 nil 空切片
func (l *WishlistLogicImpl) ListWishlist(ctx context.Context, userId int64, limit int) ([]*entity.Wishlist, error) {
	list, err := l.repo.ListWishlistByUserId(ctx, userId, limit)
	if err != nil {
		return nil, fmt.Errorf("查询收藏清单（用户 %d）: %w", userId, err)
	}
	if list == nil {
		return []*entity.Wishlist{}, nil
	}
	return list, nil
}
