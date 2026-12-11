package rpc

import (
	"context"
	"errors"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

const (
	limitPerUserKeyTemplate = "order:limit_per_user:%d" // 节目限购阈值缓存键模板
	programNotFoundCode     = 3001                      // program 服务「节目不存在」业务码
)

// CachedProgramQueryClient 节目查询端口缓存装饰器，仅缓存限购阈值，其余方法透传
type CachedProgramQueryClient struct {
	*ProgramClientImpl
	cache *cache.Client
}

var _ adapter.ProgramQueryClient = (*CachedProgramQueryClient)(nil)

// NewCachedProgramQueryClient 构造带缓存的节目查询客户端，仅用于 ProgramQueryClient 装配
func NewCachedProgramQueryClient(client *ProgramClientImpl, cli *cache.Client) *CachedProgramQueryClient {
	return &CachedProgramQueryClient{ProgramClientImpl: client, cache: cli}
}

// LimitPerUser 读取节目级限购阈值，优先读缓存，未命中回源并回填；
// 节目不存在写负缓存，传输类与其他业务错误原样返回且不缓存
func (c *CachedProgramQueryClient) LimitPerUser(ctx context.Context, programId int64) (int64, error) {
	var limit int64
	key := fmt.Sprintf(limitPerUserKeyTemplate, programId)

	err := c.cache.TakeCtx(ctx, &limit, key, func(val any) error {
		n, err := c.ProgramClientImpl.LimitPerUser(ctx, programId)
		if err != nil {
			if errors.Is(err, errProgramDetailEmpty) {
				return cache.ErrNotFound
			}
			if code, _ := common.CodeMsg(err); code == programNotFoundCode {
				return cache.ErrNotFound
			}
			return err
		}
		*val.(*int64) = n
		return nil
	})
	if err != nil {
		if c.cache.IsNotFound(err) {
			return 0, common.FromCode(programNotFoundCode, "节目不存在")
		}
		return 0, err
	}
	return limit, nil
}
