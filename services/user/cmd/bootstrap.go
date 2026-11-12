package main

import (
	"fmt"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/user/api"
	"github.com/swiftbit/ticketing-platform/services/user/internal/config"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/cache"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/persistence"
	userrpc "github.com/swiftbit/ticketing-platform/services/user/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/user/internal/trigger/handler"
)

// Build 装配 user 服务全部依赖；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[user] 配置加载完成")

	// 1. 构造 Redis；登录错误计数与登录态缓存强依赖
	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[user] Redis 已连接: %s", c.Redis.Addr)

	// 2. 构造 MySQL；用户与购票人数据强依赖 MySQL
	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[user] MySQL 已连接")

	// 3. 仓储 → 登录状态端口 → 收藏仓储 → 组合领域逻辑（HTTP 与 gRPC 共用同一实例）
	repo := persistence.NewUserRepository(infra.NewTxManager(db))
	wishlistRepo := persistence.NewWishlistRepository(infra.NewTxManager(db))
	loginStateStore := cache.NewLoginStateStore(rdb)

	userLogic := logic.NewUserLogic(repo, wishlistRepo, loginStateStore, c.Auth.Secret, c.Auth.Expire)

	// 4. 构造 HTTP 业务实现并注册 11 个业务路由（含 3 个收藏端点）
	userSvc := handler.NewUserService(userLogic)
	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, userSvc)
	})

	// 5. 构造 gRPC Server 并注册 User 服务（下单链路依赖 VerifyTicketUser，助手消费 ListWishlist）
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterUserServer(g, userrpc.NewUserRpcServer(userLogic))
	})
	logx.Infof("[user] gRPC 服务监听地址: %s", c.Rpc.ListenOn)

	logx.Infof("[user] 装配完成")

	// 6. 聚合生命周期组件：进程退出时关闭 Redis 与 MySQL 连接池
	return infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(rdb), infra.SqlCloser(db)), nil
}
