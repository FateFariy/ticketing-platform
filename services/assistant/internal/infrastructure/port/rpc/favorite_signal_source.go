package rpc

import (
	"context"
	"fmt"
	"slices"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// favoriteSource 收藏信号来源：user 收藏清单经节目属性补齐后归约
type favoriteSource struct {
	client   pb.UserClient
	programs adapter.ProgramQueryClient
	limit    int
}

var _ adapter.FavoriteSignalSource = (*favoriteSource)(nil)

// newFavoriteSignalSource 构造收藏信号来源
func newFavoriteSignalSource(client pb.UserClient, programs adapter.ProgramQueryClient,
	limit int) *favoriteSource {
	return &favoriteSource{client: client, programs: programs, limit: limit}
}

// Load 拉取收藏节目、补齐属性并归约；任一步失败返回 error，由加载器按该路不可用降级
func (c *favoriteSource) Load(ctx context.Context, userId int64) (*vo.FavoriteSignals, error) {
	resp, err := c.client.ListWishlist(ctx, &pb.ListWishlistReq{UserId: userId, Limit: int32(c.limit)})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	ids := utils.Distinct(slices.Clone(resp.GetProgramIds()))
	if c.limit > 0 {
		ids = utils.Limit(ids, c.limit)
	}
	signals := &vo.FavoriteSignals{ProgramIds: ids}
	if len(ids) == 0 {
		return signals.Reduce(nil), nil
	}
	attributes, err := c.programs.ListProgramAttributes(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("补齐收藏节目属性: %w", err)
	}
	return signals.Reduce(attributes), nil
}
