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
	programrpc "github.com/swiftbit/ticketing-platform/services/program/internal/trigger/grpc"
)

// Build 装配 program 服务依赖（骨架占位：仅 HTTP + gRPC，未接入领域与存储实现）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[program] 配置加载完成")

	// 分片约束校验；ShardCount 必须是 64 的约数
	if err := utils.ValidateShardCount(); err != nil {
		return nil, fmt.Errorf("分片数非法: %w", err)
	}

	// Redis 连接（骨架阶段保留，领域/存储实现待补齐）
	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[program] Redis 已连接: %s", c.Redis.Addr)

	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, struct{}{})
	})

	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterProgramServer(g, programrpc.NewProgramRpcServer())
	})
	logx.Infof("[program] gRPC 服务监听地址: %s", c.Rpc.ListenOn)

	logx.Infof("[program] 装配完成")
	return infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(rdb)), nil
}
