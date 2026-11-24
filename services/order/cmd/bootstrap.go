package main

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	cachepkg "github.com/swiftbit/ticketing-platform/pkg/cache"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/order/api"
	"github.com/swiftbit/ticketing-platform/services/order/internal/config"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/coord"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/rpc"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/storage"
	orderrpc "github.com/swiftbit/ticketing-platform/services/order/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/order/internal/trigger/handler"
	orderworker "github.com/swiftbit/ticketing-platform/services/order/internal/trigger/worker"
)

const programLimitCacheName = "order-limit-cache" // 限购阈值缓存实例名

// Build 装配 order 服务依赖：配置校验、存储、下游、领域用例与 HTTP/gRPC 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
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
	delay := coord.NewDelayQueue(tx, rdb, time.Now)
	createGuard := coord.NewIdempotencyGuard(rdb) // 仅创建订单使用短窗口守卫；支付与取消以订单状态裁定
	limitCounter := storage.NewLimitCounter(rdb)

	// outbox 中继：关闭时消息只落库不投递，快路径也随之关闭
	var (
		ticker     *infra.TickerRunner
		dispatcher logic.OutboxDispatcher
	)
	if c.Outbox.Enabled {
		handlers := []outbox.Handler{
			outbox.NewCreateOrderHandler(repo, outboxRepo, inventory, limitCounter,
				c.Outbox.MaxRetry, c.PayTimeout, time.Now),
			outbox.NewDelayCancelHandler(delay, time.Now),
			outbox.NewPayCancelHandler(pay),
			outbox.NewPayRefundHandler(pay),
			outbox.NewSeatReleaseTaskHandler(inventory, limitCounter),
			outbox.NewSeatConfirmTaskHandler(inventory),
			outbox.NewSeatReclaimTaskHandler(inventory, limitCounter),
		}
		relay, err := outbox.NewRelay(outboxRepo, handlers, c.Outbox.RelayOptions(), time.Now)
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
		limitCounter, dispatcher, time.Now, c.PayTimeout, c.IdempotentTTL, c.GateDelay,
	)

	var delayCancelTicker *infra.TickerRunner
	if c.DelayCancel.Enabled {
		cancelWorker := orderworker.NewDelayCancelWorker(delay, orderLogic, c.DelayCancel.BatchSize,
			c.DelayCancel.BackoffBase, c.DelayCancel.BackoffMax, time.Now)
		delayCancelTicker = infra.NewTickerRunner(cancelWorker.RunOnce,
			infra.WithInterval(c.DelayCancel.Interval))
		logx.Infof("[order] 延迟关单消费者已装配: interval=%s batch=%d backoff=%s~%s",
			c.DelayCancel.Interval, c.DelayCancel.BatchSize, c.DelayCancel.BackoffBase, c.DelayCancel.BackoffMax)
	} else {
		logx.Infof("[order] 延迟关单消费者已关闭")
	}

	apiImpl := handler.NewOrderService(orderLogic)

	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, apiImpl)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterOrderServer(g, orderrpc.NewOrderRpcServer(orderLogic))
	})
	logx.Infof("[order] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[order] gRPC 监听地址: %s", c.Rpc.ListenOn)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	components := []infra.LifecycleComponent{
		infra.CloserComponent(rdb),
		infra.CloserComponent(conn),
		infra.CloserComponent(payConn),
		infra.SqlCloser(db),
		ticker,
		delayCancelTicker,
	}
	server := infra.NewServer(httpSrv, rpcSrv, components...)

	return server, nil
}
