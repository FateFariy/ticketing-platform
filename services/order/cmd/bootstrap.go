package main

import (
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/api"
	"github.com/swiftbit/ticketing-platform/services/order/internal/config"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/coord"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/port/rpc"
	orderrpc "github.com/swiftbit/ticketing-platform/services/order/internal/trigger/grpc"
	"github.com/swiftbit/ticketing-platform/services/order/internal/trigger/handler"
)

// Build 装配 order 服务依赖：配置校验、存储、下游、领域用例与 HTTP/gRPC 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[order] 配置加载完成，下单策略=%s", c.Order.Strategy)

	// 配置与分片约束校验，非法时拒绝启动
	if err := c.Order.Validate(); err != nil {
		return nil, fmt.Errorf("订单配置非法: %w", err)
	}
	if err := utils.ValidateShardCount(); err != nil {
		return nil, fmt.Errorf("分片数非法: %w", err)
	}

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
	programs := rpc.NewProgramClientFromConn(conn)
	inventory := programs
	pay := rpc.NewPayClientFromConn(payConn)
	lock := coord.NewOrderLocker(rdb) // 仅创建策略使用；状态流转由条件更新裁定
	delay := coord.NewDelayQueue(tx, rdb, time.Now)
	createGuard := coord.NewIdempotencyGuard(rdb) // 仅创建订单使用短窗口守卫；支付与取消以订单状态裁定

	// outbox 中继：关闭时消息只落库不投递，快路径也随之关闭
	var (
		relay      *outbox.Relay
		dispatcher logic.OutboxDispatcher
	)
	if c.Order.Outbox.Enabled {
		handlers := []outbox.Handler{outbox.NewDelayCancelHandler(delay, time.Now)}
		for _, operate := range []enum.SeatOperateType{
			enum.SeatOperateRelease, enum.SeatOperateConfirm, enum.SeatOperateRefund,
		} {
			handler, err := outbox.NewSeatTaskHandler(inventory, operate)
			if err != nil {
				return nil, fmt.Errorf("装配座位消息处理器失败: %w", err)
			}
			handlers = append(handlers, handler)
		}
		relay, err = outbox.NewRelay(outboxRepo, handlers,
			c.Order.Outbox.RelayOptions(), time.Now)
		if err != nil {
			return nil, fmt.Errorf("装配 outbox 中继失败: %w", err)
		}
		dispatcher = relay
	} else {
		logx.Infof("[order] outbox 中继已关闭，消息仅落库不投递")
	}

	orderLogic, err := logic.NewTicketOrderLogic(repo, outboxRepo, inventory, programs, pay, lock, createGuard, dispatcher,
		time.Now, c.Order.PayTimeout, c.Order.IdempotentTTL, c.Order.LockTTL, c.Order.Strategy,
	)
	if err != nil {
		return nil, fmt.Errorf("装配订单用例失败: %w", err)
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
		relay,
	}
	server := infra.NewServer(httpSrv, rpcSrv, components...)

	return server, nil
}
