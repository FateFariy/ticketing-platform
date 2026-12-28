package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
)

// FavoriteLogicImpl 收藏领域用例实现：幂等写入、按用户隔离、清单聚合节目摘要
type FavoriteLogicImpl struct {
	repo     adapter.FavoriteRepository
	programs adapter.ProgramQueryClient
}

// 编译期断言：实现收藏角色接口
var _ FavoriteLogic = (*FavoriteLogicImpl)(nil)

// NewFavoriteLogicImpl 构造收藏领域服务；repo 与 programs 由 cmd/bootstrap 装配注入
func NewFavoriteLogicImpl(repo adapter.FavoriteRepository, programs adapter.ProgramQueryClient) *FavoriteLogicImpl {
	return &FavoriteLogicImpl{repo: repo, programs: programs}
}

// AddFavorite 添加收藏；重复收藏由仓储按复合主键幂等处理
func (l *FavoriteLogicImpl) AddFavorite(ctx context.Context, favorite *entity.Favorite) error {
	return l.repo.InsertFavorite(ctx, favorite)
}

// DeleteFavorite 取消收藏；关系不存在由仓储幂等处理
func (l *FavoriteLogicImpl) DeleteFavorite(ctx context.Context, userId, programId int64) error {
	return l.repo.DeleteFavorite(ctx, &entity.Favorite{UserId: userId, ProgramId: programId})
}

// IsFavorite 判断该用户是否已收藏该节目
func (l *FavoriteLogicImpl) IsFavorite(ctx context.Context, userId, programId int64) (bool, error) {
	count, err := l.repo.CountFavoriteByUserAndProgram(ctx, userId, programId)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListFavoriteProgramIds 取该用户最近收藏的前 limit 个节目 ID
func (l *FavoriteLogicImpl) ListFavoriteProgramIds(ctx context.Context, userId int64, limit int) ([]int64, error) {
	relations, err := l.repo.ListFavoriteByUserId(ctx, userId, 1, limit)
	if err != nil {
		return nil, err
	}
	return utils.Map(relations, func(w *entity.Favorite) int64 { return w.ProgramId }), nil
}

// ListFavorite 分页列出收藏条目：先取总数与该页关系，再按去重后的 programId 一次批量取摘要，
// 最后按关系原顺序组装；未命中的节目按已失效返回且不丢弃关系，节目端口失败时整次查询失败
func (l *FavoriteLogicImpl) ListFavorite(ctx context.Context, userId int64, page, pageSize int) ([]*vo.FavoriteItem, int64, error) {
	total, err := l.repo.CountFavorite(ctx, userId)
	if err != nil {
		return nil, 0, err
	}
	relations, err := l.repo.ListFavoriteByUserId(ctx, userId, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	if len(relations) == 0 {
		return []*vo.FavoriteItem{}, total, nil
	}

	programIds := utils.Map(relations, func(w *entity.Favorite) int64 { return w.ProgramId })
	briefs, err := l.programs.ListProgramBriefs(ctx, programIds)
	if err != nil {
		return nil, 0, err
	}
	byProgramId := utils.MapBy(briefs, func(item *vo.FavoriteItem) (int64, *vo.FavoriteItem) {
		return item.ProgramId, item
	})

	items := make([]*vo.FavoriteItem, 0, len(relations))
	for _, relation := range relations {
		item, ok := byProgramId[relation.ProgramId]
		if !ok {
			item = &vo.FavoriteItem{
				ProgramId:   relation.ProgramId,
				ShelfStatus: enum.ShelfStatusInvalid,
				Genres:      []string{},
			}
		}
		items = append(items, item)
	}
	return items, total, nil
}
