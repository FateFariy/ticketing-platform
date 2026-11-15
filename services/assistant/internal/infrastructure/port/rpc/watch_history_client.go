package rpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// WatchHistoryClientImpl 包装 order 服务的只读观看历史接口
type WatchHistoryClientImpl struct {
	client pb.OrderClient
}

var _ adapter.WatchHistoryClient = (*WatchHistoryClientImpl)(nil)

// NewWatchHistoryClient 构造观看历史客户端
func NewWatchHistoryClient(client pb.OrderClient) *WatchHistoryClientImpl {
	return &WatchHistoryClientImpl{client: client}
}

// NewWatchHistoryClientFromConn 从出站连接构造观看历史客户端，供 bootstrap 使用
func NewWatchHistoryClientFromConn(conn *grpc.ClientConn) *WatchHistoryClientImpl {
	return NewWatchHistoryClient(pb.NewOrderClient(conn))
}

// ListWatchedPrograms 取用户看过的节目 ID，丢弃订单侧标题与观看时间；
// 未实现时返回 nil 信号表示该路不可用
func (c *WatchHistoryClientImpl) ListWatchedPrograms(ctx context.Context, userId int64, limit int) (*vo.WatchSignals, error) {
	resp, err := c.client.ListWatchedPrograms(ctx, &pb.ListWatchedProgramsReq{UserId: userId, Limit: int32(limit)})
	if err != nil {
		if status.Code(err) == codes.Unimplemented {
			return nil, nil
		}
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	ids := utils.Map(resp.GetPrograms(), func(item *pb.WatchedProgramItem) int64 { return item.GetProgramId() })
	return &vo.WatchSignals{ProgramIds: ids}, nil
}
