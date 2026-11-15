package rpc

import (
	"context"
	"slices"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// WishlistClientImpl 包装 user 服务的只读收藏清单接口
type WishlistClientImpl struct {
	client pb.UserClient
}

var _ adapter.WishlistClient = (*WishlistClientImpl)(nil)

// NewWishlistClient 构造收藏清单客户端
func NewWishlistClient(client pb.UserClient) *WishlistClientImpl {
	return &WishlistClientImpl{client: client}
}

// NewWishlistClientFromConn 从出站连接构造收藏清单客户端
func NewWishlistClientFromConn(conn *grpc.ClientConn) *WishlistClientImpl {
	return NewWishlistClient(pb.NewUserClient(conn))
}

// ListWishlist 取用户收藏的节目 ID；未实现时返回 nil 信号表示该路不可用
func (c *WishlistClientImpl) ListWishlist(ctx context.Context, userId int64, limit int) (*vo.FavoriteSignals, error) {
	resp, err := c.client.ListWishlist(ctx, &pb.ListWishlistReq{UserId: userId, Limit: int32(limit)})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return nil, nil
		}
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	return &vo.FavoriteSignals{ProgramIds: slices.Clone(resp.GetProgramIds())}, nil
}
