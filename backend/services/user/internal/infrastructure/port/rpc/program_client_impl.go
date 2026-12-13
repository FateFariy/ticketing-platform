// Package rpc 提供 user 域出站 gRPC 适配
package rpc

import (
	"context"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
)

// programListed 节目服务中的上架标记
const programListed int32 = 1

// ProgramClientImpl 通过 program gRPC 连接补齐收藏条目的节目摘要
type ProgramClientImpl struct {
	client pb.ProgramClient
}

var _ adapter.ProgramQueryClient = (*ProgramClientImpl)(nil)

// NewProgramClient 构造节目客户端
func NewProgramClient(client pb.ProgramClient) *ProgramClientImpl {
	return &ProgramClientImpl{client: client}
}

// NewProgramClientFromConn 从出站连接构造节目客户端，供 bootstrap 使用
func NewProgramClientFromConn(conn *grpc.ClientConn) *ProgramClientImpl {
	return NewProgramClient(pb.NewProgramClient(conn))
}

// ListProgramBriefs 按 ID 批量取节目摘要并映射为收藏条目摘要，错误口径与 order 的节目客户端一致
func (c *ProgramClientImpl) ListProgramBriefs(ctx context.Context, programIds []int64) ([]*vo.WishlistItem, error) {
	resp, err := c.client.ListPrograms(ctx, &pb.ListProgramsReq{ProgramIds: programIds})
	if err != nil {
		return nil, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return nil, common.NewBizError(int(resp.GetCode()), resp.GetMsg())
	}
	return utils.Map(resp.GetPrograms(), func(p *pb.ProgramSummary) *vo.WishlistItem {
		return &vo.WishlistItem{
			ProgramId:   p.GetProgramId(),
			ShelfStatus: mapShelfStatus(p.GetListed()),
			Title:       p.GetTitle(),
			ImageUrl:    p.GetImageUrl(),
			City:        p.GetCity(),
			Venue:       p.GetVenue(),
			ShowTime:    p.GetShowTime(),
			MinPrice:    p.GetMinPrice(),
			Genres:      utils.CloneNonNil(p.GetGenres()),
		}
	}), nil
}

// mapShelfStatus 把节目服务的 listed 标记映射为收藏条目状态：上架记在售，其余记已下架
func mapShelfStatus(listed int32) enum.ShelfStatus {
	if listed == programListed {
		return enum.ShelfStatusOnSale
	}
	return enum.ShelfStatusOffShelf
}
