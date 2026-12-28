package main

import (
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/pay"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	mqpkg "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/pay/api"
	svcconfig "github.com/swiftbit/ticketing-platform/services/pay/internal/config"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/infrastructure/port/channel"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/infrastructure/port/rpc"
	paygrpc "github.com/swiftbit/ticketing-platform/services/pay/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/pay/internal/trigger/handler"
	paymq "github.com/swiftbit/ticketing-platform/services/pay/internal/trigger/mq"
)

// Build 装配 pay 服务依赖：渠道工厂、出站连接、领域用例与 gRPC 入口；任何依赖失败都返回 error（fail-fast）
func Build(c *svcconfig.Config) (*infra.Server, error) {
	logx.Infof("[pay] 配置加载完成")

	// 构造渠道工厂并注册已启用渠道
	factory := channel.NewPayChannelFactory()
	if len(c.Pay.EnabledChannels) == 0 {
		return nil, fmt.Errorf("pay 服务未配置任何启用渠道，请在 Pay.EnabledChannels 中至少添加一项")
	}
	for _, ch := range c.Pay.EnabledChannels {
		switch ch {
		case "mock":
			factory.Register("mock", channel.NewMockPayChannel())
		default:
			return nil, fmt.Errorf("pay 服务未实现渠道 %q，当前仅支持 mock", ch)
		}
	}
	logx.Infof("[pay] 渠道工厂注册完成: %v", c.Pay.EnabledChannels)

	// 连接 order gRPC
	if c.Grpc.OrderAddr == "" {
		return nil, fmt.Errorf("订单服务地址未配置")
	}
	conn, err := infra.DialGrpc(c.Grpc.OrderAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 order 服务失败: %w", err)
	}
	logx.Infof("[pay] order gRPC 已连接: %s", c.Grpc.OrderAddr)

	// 构造 notifier 和 payLogic
	notifier := rpc.NewOrderNotifierClientFromConn(conn)
	payLogic := logic.NewPayLogic(factory, notifier, time.Now)

	orderEventsCfg := c.RocketMQ.Compose(c.OrderEvents)
	orderEventConsumer, err := mqpkg.NewConsumer(&orderEventsCfg, paymq.NewOrderEventConsumer(payLogic).Handle)
	if err != nil {
		return nil, fmt.Errorf("装配订单事件消费者失败: %w", err)
	}
	logx.Infof("[pay] 订单事件消费者已装配: topic=%s group=%s", c.OrderEvents.Topic, c.OrderEvents.Group)

	// 构造 handler / grpc server
	payService := handler.NewPayService(payLogic)
	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, payService)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterPayServer(g, paygrpc.NewPayRpcServer(payLogic))
	})
	logx.Infof("[pay] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[pay] gRPC 监听地址: %s", c.Rpc.ListenOn)

	return infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(conn), orderEventConsumer), nil
}
