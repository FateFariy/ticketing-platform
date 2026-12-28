// Package rpc 提供 program 域出站 gRPC 适配
package rpc

import (
	"context"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
)

// FavoriteClientImpl 通过 user.IsFavorite 单点查询收藏状态
type FavoriteClientImpl struct {
	client pb.UserClient
}

var _ adapter.FavoriteClient = (*FavoriteClientImpl)(nil)

// NewFavoriteClient 构造收藏状态客户端
func NewFavoriteClient(client pb.UserClient) *FavoriteClientImpl {
	return &FavoriteClientImpl{client: client}
}

// NewFavoriteClientFromConn 从出站连接构造收藏状态客户端，供 bootstrap 使用
func NewFavoriteClientFromConn(conn *grpc.ClientConn) *FavoriteClientImpl {
	return NewFavoriteClient(pb.NewUserClient(conn))
}

// IsFavorite 单点查询收藏状态；传输失败映射为不可用，下游业务码原样上抛
func (c *FavoriteClientImpl) IsFavorite(ctx context.Context, userId, programId int64) (bool, error) {
	resp, err := c.client.IsFavorite(ctx, &pb.IsFavoriteReq{UserId: userId, ProgramId: programId})
	if err != nil {
		return false, common.ErrUnavailable.Wrap(err)
	}
	if resp.GetCode() != 0 {
		return false, common.FromCode(int(resp.GetCode()), resp.GetMsg())
	}
	return resp.GetIsFavorite(), nil
}
