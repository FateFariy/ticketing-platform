package rpc

import (
	"context"
	"strconv"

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
func (c *WishlistClientImpl) ListWishlist(ctx context.Context, userId string, limit int32) (*vo.FavoriteSignals, error) {
	uid, err := strconv.ParseInt(userId, 10, 64)
	if err != nil {
		return nil, common.ErrInvalidParam
	}
	resp, err := c.client.ListWishlist(ctx, &pb.ListWishlistReq{UserId: uid, Limit: limit})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return nil, nil
		}
		return nil, common.WrapErr(common.ErrUnavailable.Code, common.ErrUnavailable.Msg, err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	ids := make([]int64, 0, len(resp.GetProgramIds()))
	ids = append(ids, resp.GetProgramIds()...)
	return &vo.FavoriteSignals{ProgramIds: ids}, nil
}
