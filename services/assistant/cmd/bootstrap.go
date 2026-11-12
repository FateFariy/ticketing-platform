package main

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/rest"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/api"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/storage"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/trigger/handler"
)

// Build 装配 assistant 服务的最小启动依赖：配置校验、存储、仓储、领域逻辑与 HTTP 入站
func Build(c config.Config) (*rest.Server, func() error, error) {
	db := infra.NewMySQL(c.Mysql)
	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}

	tx := infra.NewTxManager(db)
	conversations := persistence.NewConversationRepository(tx)
	messages := persistence.NewConversationMessageRepository(tx)
	runs := persistence.NewAgentRunRepository(tx)

	registry := logic.NewRunRegistry(storage.NewRedisAbortSignal(rdb))
	go func() {
		if err := registry.Subscribe(context.Background()); err != nil {
			logx.Errorf("[assistant] 订阅中止信号失败: %v", err)
		}
	}()

	assistantLogic := logic.NewAssistantLogic(&logic.LogicDeps{
		Conversations: conversations,
		Messages:      messages,
		Runs:          runs,
		Registry:      registry,
		Runner:        logic.NewStubAgentRunner(100 * time.Millisecond),
		LeaseTTL:      c.Conversation.LeaseTTL,
		TouchInterval: c.Conversation.TouchInterval,
		HistoryRounds: c.History.HistoryRounds,
		Owner:         utils.GenerateUUIDWithoutHyphen(),
		Now:           time.Now,
		NewId:         utils.GenerateUUIDWithoutHyphen,
	})

	assistantService := handler.NewAssistantService(assistantLogic)
	httpSrv := infra.NewHTTPServer(c.Http, func(server *rest.Server) {
		server.Use(handler.IdentityMiddleware)
		api.RegisterHandlers(server, assistantService)
	})

	server := infra.NewServer(httpSrv, nil, infra.CloserComponent(rdb), infra.SqlCloser(db))
	closeFn := func() error {
		proc.Shutdown()
		server.Stop()
		return nil
	}
	return httpSrv, closeFn, nil
}
