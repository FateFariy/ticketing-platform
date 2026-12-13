package main

import (
	"fmt"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/auth/tokenstore"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/user/api"
	"github.com/swiftbit/ticketing-platform/services/user/internal/config"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/cache"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/user/internal/infrastructure/port/rpc"
	userrpc "github.com/swiftbit/ticketing-platform/services/user/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/user/internal/trigger/handler"
)

// Build 装配 user 服务依赖：存储、仓储、登录状态端口、领域逻辑与 HTTP/gRPC 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[user] 配置加载完成")

	// 鉴权密钥非法时拒绝启动，避免签发/校验不可用的 token
	if err := auth.ValidateSecret(c.Auth.Secret); err != nil {
		return nil, fmt.Errorf("鉴权密钥配置非法: %w", err)
	}
	if err := auth.ValidateSecret(c.Auth.RefreshSecret); err != nil {
		return nil, fmt.Errorf("refresh 鉴权密钥配置非法: %w", err)
	}

	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[user] Redis 已连接: %s", c.Redis.Addr)

	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[user] MySQL 已连接: %s/%s", c.Mysql.Addr, c.Mysql.DbName)

	// 收藏清单需要向 program 批量补齐节目摘要，连接建立失败即拒绝启动
	conn, err := infra.DialGrpc(c.Grpc.ProgramAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 program 服务失败: %w", err)
	}
	logx.Infof("[user] program gRPC 已连接: %s", c.Grpc.ProgramAddr)

	// 仓储、节目查询端口与登录状态端口注入同一领域逻辑，HTTP 与 gRPC 共用该实例
	repo := persistence.NewUserRepository(infra.NewTxManager(db))
	wishlistRepo := persistence.NewWishlistRepository(infra.NewTxManager(db))
	programs := rpc.NewProgramClientFromConn(conn)
	loginStateStore := cache.NewLoginStateStore(rdb)
	tokenStore := tokenstore.NewRedisStore(rdb)
	userLogic := logic.NewUserLogic(repo, wishlistRepo, programs, loginStateStore, tokenStore, c.Auth.Secret,
		c.Auth.Expire, c.Auth.RefreshSecret, c.Auth.RefreshExpire)

	userSvc := handler.NewUserService(userLogic)
	authMiddleware := rest.Middleware(auth.Middleware(c.Auth.Secret, auth.WithTokenValidator(tokenstore.NewValidator(tokenStore))))
	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, userSvc, authMiddleware)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterUserServer(g, userrpc.NewUserRpcServer(userLogic))
	})
	logx.Infof("[user] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[user] gRPC 监听地址: %s", c.Rpc.ListenOn)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	server := infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(rdb), infra.CloserComponent(conn), infra.SqlCloser(db))

	return server, nil
}
