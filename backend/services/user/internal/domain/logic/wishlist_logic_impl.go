package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
)

// WishlistLogicImpl 收藏领域用例实现：幂等写入、按用户隔离、清单聚合节目摘要
type WishlistLogicImpl struct {
	repo     adapter.WishlistRepository
	programs adapter.ProgramQueryClient
}

// 编译期断言：实现收藏角色接口
var _ WishlistLogic = (*WishlistLogicImpl)(nil)

// NewWishlistLogicImpl 构造收藏领域服务；repo 与 programs 由 cmd/bootstrap 装配注入
func NewWishlistLogicImpl(repo adapter.WishlistRepository, programs adapter.ProgramQueryClient) *WishlistLogicImpl {
	return &WishlistLogicImpl{repo: repo, programs: programs}
}

// AddWishlist 添加收藏；重复收藏由仓储按复合主键幂等处理
func (l *WishlistLogicImpl) AddWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	return l.repo.InsertWishlist(ctx, wishlist)
}

// DeleteWishlist 取消收藏；关系不存在由仓储幂等处理
func (l *WishlistLogicImpl) DeleteWishlist(ctx context.Context, userId, programId int64) error {
	return l.repo.DeleteWishlist(ctx, &entity.Wishlist{UserId: userId, ProgramId: programId})
}

// ListWishlistProgramIds 取该用户最近收藏的前 limit 个节目 ID
func (l *WishlistLogicImpl) ListWishlistProgramIds(ctx context.Context, userId int64, limit int) ([]int64, error) {
	relations, err := l.repo.ListWishlistByUserId(ctx, userId, 1, limit)
	if err != nil {
		return nil, err
	}
	return utils.Map(relations, func(w *entity.Wishlist) int64 { return w.ProgramId }), nil
}

// ListWishlist 分页列出收藏条目：先取总数与该页关系，再按去重后的 programId 一次批量取摘要，
// 最后按关系原顺序组装；未命中的节目按已失效返回且不丢弃关系，节目端口失败时整次查询失败
func (l *WishlistLogicImpl) ListWishlist(ctx context.Context, userId int64, page, pageSize int) ([]*vo.WishlistItem, int64, error) {
	total, err := l.repo.CountWishlist(ctx, userId)
	if err != nil {
		return nil, 0, err
	}
	relations, err := l.repo.ListWishlistByUserId(ctx, userId, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	if len(relations) == 0 {
		return []*vo.WishlistItem{}, total, nil
	}

	programIds := utils.Map(relations, func(w *entity.Wishlist) int64 { return w.ProgramId })
	briefs, err := l.programs.ListProgramBriefs(ctx, programIds)
	if err != nil {
		return nil, 0, err
	}
	byProgramId := utils.MapBy(briefs, func(item *vo.WishlistItem) (int64, *vo.WishlistItem) {
		return item.ProgramId, item
	})

	items := make([]*vo.WishlistItem, 0, len(relations))
	for _, relation := range relations {
		item, ok := byProgramId[relation.ProgramId]
		if !ok {
			item = &vo.WishlistItem{
				ProgramId:   relation.ProgramId,
				ShelfStatus: enum.ShelfStatusInvalid,
				Genres:      []string{},
			}
		}
		items = append(items, item)
	}
	return items, total, nil
}
