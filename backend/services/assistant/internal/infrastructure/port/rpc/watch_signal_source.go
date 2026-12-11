package rpc

import (
	"context"
	"fmt"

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

// watchSource 观看历史信号来源：已支付订单经节目属性补齐后归约
type watchSource struct {
	client   pb.OrderClient
	programs adapter.ProgramQueryClient
	limit    int
}

var _ adapter.WatchSignalSource = (*watchSource)(nil)

// newWatchSignalSource 构造观看历史信号来源
func newWatchSignalSource(client pb.OrderClient, programs adapter.ProgramQueryClient,
	limit int) *watchSource {
	return &watchSource{client: client, programs: programs, limit: limit}
}

// Load 由已支付订单推导观看历史、补齐属性并归约；任一步失败返回 error，由加载器按该路不可用降级
func (c *watchSource) Load(ctx context.Context, userId int64) (*vo.WatchSignals, error) {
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
	ids := utils.Distinct(utils.Map(resp.GetOrders(), func(item *pb.OrderItem) int64 { return item.GetProgramId() }))
	if c.limit > 0 {
		ids = utils.Limit(ids, c.limit)
	}
	signals := &vo.WatchSignals{ProgramIds: ids}
	if len(ids) == 0 {
		return signals.Reduce(nil), nil
	}
	attributes, err := c.programs.ListProgramAttributes(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("补齐观看历史节目属性: %w", err)
	}
	return signals.Reduce(attributes), nil
}
