package rpc

import (
	"context"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	watchOrderPageSize = 50 // order 列表分页上限
	orderStatusPaid    = 1  // 订单状态：已支付
)

// WatchHistoryClientImpl 包装 order 服务的只读观看历史接口，来源为用户已支付订单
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

// ListWatchedPrograms 由已支付订单推导观看历史，丢弃订单明细只消费节目 ID
func (c *WatchHistoryClientImpl) ListWatchedPrograms(ctx context.Context, userId int64, limit int) (*vo.WatchSignals, error) {
	status := int32(orderStatusPaid)
	resp, err := c.client.ListOrders(ctx, &pb.ListOrdersReq{
		UserId:   userId,
		Status:   &status,
		PageSize: watchOrderPageSize,
		Page:     1,
	})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	ids := utils.Map(resp.GetOrders(), func(item *pb.OrderItem) int64 { return item.GetProgramId() })
	ids = utils.Distinct(ids, func(id int64) int64 { return id })
	return &vo.WatchSignals{ProgramIds: utils.Limit(ids, limit)}, nil
}
