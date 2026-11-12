package main

import (
	"context"
	"fmt"
	"time"

	"github.com/zeromicro/go-zero/rest"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/api"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/agent"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/llm"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/storage"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/trigger/handler"
)

// Build 装配 assistant 服务依赖：对话模型、存储、仓储、领域逻辑与 HTTP 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[assistant] 配置加载完成")

	runner, err := newAgentRunner(c)
	if err != nil {
		return nil, err
	}
	logx.Infof("[assistant] 对话模型已就绪")

	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[assistant] MySQL 已连接: %s/%s", c.Mysql.Addr, c.Mysql.DbName)
	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[assistant] Redis 已连接: %s", c.Redis.Addr)

	tx := infra.NewTxManager(db)
	conversations := persistence.NewConversationRepository(tx)
	turns := persistence.NewConversationTurnRepository(tx)
	runs := persistence.NewAgentRunRepository(tx)

	registry := logic.NewRunRegistry(storage.NewRedisAbortSignal(rdb))
	// 订阅跨实例中止信号；订阅失败只记录日志，不阻断启动
	go func() {
		if err := registry.Subscribe(context.Background()); err != nil {
			logx.Errorf("[assistant] 订阅中止信号失败: %v", err)
		}
	}()

	assistantLogic := logic.NewAssistantLogic(&logic.LogicDeps{
		ConversationsRepo: conversations,
		TurnsRepo:         turns,
		RunsRepo:          runs,
		Registry:          registry,
		Runner:            runner,
		LeaseTTL:          c.Conversation.LeaseTTL,
		TouchInterval:     c.Conversation.TouchInterval,
		HistoryRounds:     c.History.HistoryRounds,
		Owner:             utils.GenerateUUIDWithoutHyphen(),
		Now:               time.Now,
		NewId:             utils.GenerateUUIDWithoutHyphen,
	})

	assistantService := handler.NewAssistantService(assistantLogic)
	httpSrv := infra.NewHTTPServer(c.Http, func(server *rest.Server) {
		server.Use(handler.IdentityMiddleware)
		api.RegisterHandlers(server, assistantService)
	})
	logx.Infof("[assistant] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	server := infra.NewServer(httpSrv, nil, infra.CloserComponent(rdb), infra.SqlCloser(db))

	return server, nil
}

// newAgentRunner 构造治理链后的对话模型与真实单轮运行器
func newAgentRunner(c *config.Config) (adapter.AgentRunner, error) {
	chatModel, err := llm.NewChatModel(context.Background(), c.LLM)
	if err != nil {
		return nil, fmt.Errorf("构造对话模型失败: %w", err)
	}
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       chatModel,
		Instruction: agent.SystemPrompt(),
		MaxStep:     c.Agent.MaxStep,
	})
	if err != nil {
		return nil, fmt.Errorf("构造单轮运行器失败: %w", err)
	}
	return runner, nil
}
