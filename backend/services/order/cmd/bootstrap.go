package main

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/auth/tokenstore"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	cachepkg "github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	mq "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/order/api"
	"github.com/swiftbit/ticketing-platform/services/order/internal/config"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/coord"
	portmq "github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/mq"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/rpc"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/storage"
	orderrpc "github.com/swiftbit/ticketing-platform/services/order/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/order/internal/trigger/handler"
	triggermq "github.com/swiftbit/ticketing-platform/services/order/internal/trigger/mq"
)

const programLimitCacheName = "order-limit-cache" // 限购阈值缓存实例名

// Build 装配 order 服务依赖：配置校验、存储、下游、领域用例与 HTTP/gRPC 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	if err := auth.ValidateSecret(c.Auth.Secret); err != nil {
		return nil, fmt.Errorf("鉴权密钥配置非法: %w", err)
	}
	logx.Infof("[order] 配置加载完成")

	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[order] MySQL 已连接: %s/%s", c.Mysql.Addr, c.Mysql.DbName)
	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[order] Redis 已连接: %s", c.Redis.Addr)
	conn, err := infra.DialGrpc(c.Grpc.ProgramAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 program 服务失败: %w", err)
	}
	logx.Infof("[order] program gRPC 已连接: %s", c.Grpc.ProgramAddr)

	if c.Grpc.PayAddr == "" {
		return nil, fmt.Errorf("支付服务地址未配置")
	}
	payConn, err := infra.DialGrpc(c.Grpc.PayAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 pay 服务失败: %w", err)
	}
	logx.Infof("[order] pay gRPC 已连接: %s", c.Grpc.PayAddr)

	tx := infra.NewTxManager(db)
	repo := persistence.NewTicketOrderRepository(tx)
	outboxRepo := persistence.NewOutboxRepository(tx)
	programCache, err := cachepkg.New(c.Redis, cachepkg.Options{
		Name:           programLimitCacheName,
		Expiry:         c.ProgramLimitCache.TTL,
		NotFoundExpiry: c.ProgramLimitCache.NotFoundTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化限购阈值缓存失败: %w", err)
	}
	logx.Infof("[order] 限购阈值缓存已装配: name=%s, TTL=%s, NotFoundTTL=%s",
		programLimitCacheName, c.ProgramLimitCache.TTL, c.ProgramLimitCache.NotFoundTTL)
	programClient := rpc.NewProgramClientFromConn(conn)
	programs := rpc.NewCachedProgramQueryClient(programClient, programCache) // 仅限购阈值走缓存
	inventory := programClient                                               // 库存写路径不经过缓存装饰
	pay := rpc.NewPayClientFromConn(payConn)
	createGuard := coord.NewIdempotencyGuard(rdb) // 仅创建订单使用短窗口守卫；支付与取消以订单状态裁定
	limitCounter := storage.NewLimitCounter(rdb)
	orderEventsCfg := c.RocketMQ.Compose(c.OrderEvents)
	producer, err := mq.NewProducer(&orderEventsCfg)
	if err != nil {
		return nil, fmt.Errorf("初始化 RocketMQ 生产者失败: %w", err)
	}
	logx.Infof("[order] RocketMQ 生产者已装配: topic=%s group=%s", c.OrderEvents.Topic, c.OrderEvents.Group)
	delayCancelHandler, err := portmq.NewDelayCancelHandler(producer, c.DelayCancel.Topic, time.Now)
	if err != nil {
		return nil, fmt.Errorf("初始化延迟取消消息 Handler 失败: %w", err)
	}

	// outbox 中继：关闭时消息只落库不投递，快路径也随之关闭
	var (
		ticker     *infra.TickerRunner
		dispatcher logic.OutboxDispatcher
	)
	if c.Outbox.Enabled {
		cancelled, paid, refunded, err := portmq.NewOrderEventHandlers(producer, c.OrderEvents.Topic, limitCounter, time.Now)
		if err != nil {
			return nil, fmt.Errorf("构造订单事件 Handler 失败: %w", err)
		}
		orderHandler := outbox.NewCreateOrderHandler(repo, outboxRepo, inventory, programs, limitCounter,
			c.Outbox.MaxRetry, c.PayTimeout, time.Now)
		relay, err := outbox.NewRelay(outboxRepo, []outbox.Handler{orderHandler, delayCancelHandler,
			cancelled, paid, refunded}, c.Outbox.RelayOptions(), time.Now)
		if err != nil {
			return nil, fmt.Errorf("装配 outbox 中继失败: %w", err)
		}
		dispatcher = relay
		ticker = infra.NewTickerRunner(func(ctx context.Context) error {
			_, err := relay.RunOnce(ctx)
			return err
		}, infra.WithInterval(c.Outbox.Interval))
	} else {
		logx.Infof("[order] outbox 中继已关闭，消息仅落库不投递")
	}

	orderLogic := logic.NewTicketOrderLogic(repo, outboxRepo, inventory, programs, pay, createGuard,
		limitCounter, dispatcher, time.Now, c.PayTimeout, c.IdempotentTTL,
	)

	delayCancelConsumer := triggermq.NewDelayCancelConsumer(orderLogic)
	delayCancelCfg := c.RocketMQ.Compose(c.DelayCancel)
	delayConsumer, err := mq.NewConsumer(&delayCancelCfg, delayCancelConsumer.Handle)
	if err != nil {
		return nil, fmt.Errorf("初始化延迟取消消费者失败: %w", err)
	}
	logx.Infof("[order] 延迟取消消费者已装配: topic=%s group=%s", c.DelayCancel.Topic, c.DelayCancel.Group)

	apiImpl := handler.NewOrderService(orderLogic)

	tokenValidator := tokenstore.NewValidator(tokenstore.NewRedisStore(rdb))
	authMiddleware := rest.Middleware(auth.Middleware(c.Auth.Secret, auth.WithTokenValidator(tokenValidator)))
	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, apiImpl, authMiddleware)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterOrderServer(g, orderrpc.NewOrderRpcServer(orderLogic))
	})
	logx.Infof("[order] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[order] gRPC 监听地址: %s", c.Rpc.ListenOn)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	server := infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(rdb), infra.CloserComponent(conn),
		infra.CloserComponent(payConn), infra.SqlCloser(db), producer, ticker, delayConsumer,
	)

	return server, nil
}
