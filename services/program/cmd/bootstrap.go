package main

import (
	"fmt"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/api"
	"github.com/swiftbit/ticketing-platform/services/program/internal/config"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/port/storage"
	programrpc "github.com/swiftbit/ticketing-platform/services/program/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/program/internal/trigger/handler"
)

// Build 装配 program 服务全部依赖；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[program] 配置加载完成")

	// 分片约束校验；ShardCount 必须是 64 的约数
	if err := utils.ValidateShardCount(); err != nil {
		return nil, fmt.Errorf("分片数非法: %w", err)
	}

	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[program] Redis 已连接: %s", c.Redis.Addr)

	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[program] MySQL 已连接: %s/%s", c.Mysql.Addr, c.Mysql.DbName)

	repo := persistence.NewProgramRepository(db)
	remainStore := storage.NewSeatRemainStore(rdb)
	programLogic := logic.NewProgramQueryImpl(repo, remainStore)
	programSvc := handler.NewProgramService(programLogic)

	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, programSvc)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterProgramServer(g, programrpc.NewProgramRpcServer(programLogic))
	})

	logx.Infof("[program] HTTP 服务监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[program] gRPC 服务监听地址: %s", c.Rpc.ListenOn)
	logx.Infof("[program] 装配完成")

	return infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(rdb), infra.SqlCloser(db)), nil
}
