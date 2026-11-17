package main

import (
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/pay"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/pay/api"
	svcconfig "github.com/swiftbit/ticketing-platform/services/pay/internal/config"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/infrastructure/port/rpc"
	paygrpc "github.com/swiftbit/ticketing-platform/services/pay/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/trigger/handler"
)

// Build 装配 pay 服务依赖：出站连接、领域用例与 gRPC 入口；任何依赖失败都返回 error（fail-fast）
func Build(c *svcconfig.Config) (*infra.Server, error) {
	logx.Infof("[pay] 配置加载完成")

	if c.Grpc.OrderAddr == "" {
		return nil, fmt.Errorf("订单服务地址未配置")
	}
	conn, err := infra.DialGrpc(c.Grpc.OrderAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 order 服务失败: %w", err)
	}
	logx.Infof("[pay] order gRPC 已连接: %s", c.Grpc.OrderAddr)

	notifier := rpc.NewOrderNotifierClientFromConn(conn)
	payLogic, err := logic.NewPayLogic(notifier, time.Now)
	if err != nil {
		return nil, fmt.Errorf("装配支付用例失败: %w", err)
	}

	payService := handler.NewPayService(payLogic)
	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, payService)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterPayServer(g, paygrpc.NewPayRpcServer(payLogic))
	})
	logx.Infof("[pay] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[pay] gRPC 监听地址: %s", c.Rpc.ListenOn)

	return infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(conn)), nil
}
