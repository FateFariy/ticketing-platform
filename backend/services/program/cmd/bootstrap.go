package main

import (
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	cachepkg "github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	mqpkg "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/program/api"
	"github.com/swiftbit/ticketing-platform/services/program/internal/config"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/port/rpc"
	"github.com/swiftbit/ticketing-platform/services/program/internal/infrastructure/port/storage"
	programcron "github.com/swiftbit/ticketing-platform/services/program/internal/trigger/cron"
	programrpc "github.com/swiftbit/ticketing-platform/services/program/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/program/internal/trigger/handler"
	programmq "github.com/swiftbit/ticketing-platform/services/program/internal/trigger/mq"
)

// Build 装配 program 服务依赖：配置校验、存储、仓储、领域逻辑与 HTTP/gRPC 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[program] 配置加载完成")

	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[program] Redis 已连接: %s", c.Redis.Addr)

	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[program] MySQL 已连接: %s/%s", c.Mysql.Addr, c.Mysql.DbName)

	programCache, err := cachepkg.New(c.Redis, cachepkg.Options{
		Name:           "program-cache",
		Expiry:         c.ProgramCache.TTL,
		NotFoundExpiry: c.ProgramCache.NotFoundTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化节目缓存失败: %w", err)
	}
	logx.Infof("[program] 节目缓存已装配: TTL=%s, NotFoundTTL=%s", c.ProgramCache.TTL, c.ProgramCache.NotFoundTTL)

	tagCache, err := cachepkg.New(c.Redis, cachepkg.Options{
		Name:   "program-tag-cache",
		Expiry: c.TagNormalize.CacheTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化标签缓存失败: %w", err)
	}
	logx.Infof("[program] 标签缓存已装配: TTL=%s", c.TagNormalize.CacheTTL)

	typeCache, err := cachepkg.New(c.Redis, cachepkg.Options{
		Name:   "program-type-cache",
		Expiry: c.ProgramTypeCache.TTL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化节目类型缓存失败: %w", err)
	}
	logx.Infof("[program] 类型缓存已装配: TTL=%s", c.ProgramTypeCache.TTL)

	// 收藏状态经 user gRPC 单点查询；连接建立失败即拒绝启动（与 user 连 program 对称）
	userConn, err := infra.DialGrpc(c.Grpc.UserAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 user 服务失败: %w", err)
	}
	logx.Infof("[program] user gRPC 已连接: %s", c.Grpc.UserAddr)

	cachedRepo := persistence.NewCachedProgramRepository(infra.NewTxManager(db), programCache, typeCache)
	remainStore := storage.NewSeatRemainStore(rdb)
	favoriteClient := rpc.NewFavoriteClientFromConn(userConn)
	programLogic := logic.NewProgramQueryImpl(cachedRepo, remainStore, favoriteClient, time.Now)
	seatInventoryStore := storage.NewSeatInventoryStore(rdb)
	seatInventoryLogic := logic.NewSeatInventoryImpl(cachedRepo, seatInventoryStore)
	inventoryInitJob := programcron.NewInventoryInitJob(seatInventoryLogic, c.InventoryInit.AheadDays)
	inventoryInitTicker := infra.NewTickerRunner(inventoryInitJob.Handle,
		infra.WithInterval(c.InventoryInit.Interval),
		infra.WithRunImmediately(),
		infra.WithoutTimeout(),
	)
	logx.Infof("[program] 开售前库存初始化调度已装配: interval=%s aheadDays=%d",
		c.InventoryInit.Interval, c.InventoryInit.AheadDays)
	orderEventsCfg := c.RocketMQ.Compose(c.OrderEvents)
	orderEventConsumer, err := mqpkg.NewConsumer(&orderEventsCfg, programmq.NewOrderEventConsumer(seatInventoryLogic).Handle)
	if err != nil {
		return nil, fmt.Errorf("装配订单事件消费者失败: %w", err)
	}
	logx.Infof("[program] 订单事件消费者已装配: topic=%s group=%s", c.OrderEvents.Topic, c.OrderEvents.Group)
	tagNormalizer := logic.NewTagNormalize(persistence.NewCachedTagDictionary(infra.NewTxManager(db), tagCache))
	programSvc := handler.NewProgramService(programLogic)

	httpSrv := infra.NewHTTPServer(c.Http, func(s *rest.Server) {
		api.RegisterHandlers(s, programSvc)
		api.RegisterStaticRoutes(s, c.Image.Dir)
	})
	rpcSrv := infra.NewRPCServer(c.Rpc, func(g *grpc.Server) {
		pb.RegisterProgramServer(g, programrpc.NewProgramRpcServer(programLogic, seatInventoryLogic, tagNormalizer))
	})

	logx.Infof("[program] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)
	logx.Infof("[program] gRPC 监听地址: %s", c.Rpc.ListenOn)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	server := infra.NewServer(httpSrv, rpcSrv, infra.CloserComponent(rdb), infra.CloserComponent(userConn),
		infra.SqlCloser(db), orderEventConsumer, inventoryInitTicker)

	return server, nil
}
