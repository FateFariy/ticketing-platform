package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/api"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/search"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/agent"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/llm"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/rpc"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/storage"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/trigger/handler"
)

// Build 装配 assistant 服务依赖：对话模型、存储、仓储、领域逻辑与 HTTP 入站；任何依赖失败都返回 error（fail-fast）
func Build(c *config.Config) (*infra.Server, error) {
	logx.Infof("[assistant] 配置加载完成")

	db := infra.NewMySQL(c.Mysql)
	logx.Infof("[assistant] MySQL 已连接: %s/%s", c.Mysql.Addr, c.Mysql.DbName)
	rdb, err := infra.NewRedis(c.Redis)
	if err != nil {
		return nil, fmt.Errorf("初始化 Redis 失败: %w", err)
	}
	logx.Infof("[assistant] Redis 已连接: %s", c.Redis.Addr)

	programConn, err := infra.DialGrpc(c.Grpc.ProgramAddr)
	if err != nil {
		return nil, fmt.Errorf("连接 program 服务失败: %w", err)
	}
	programClient := rpc.NewProgramClientFromConn(programConn)
	userConn := dialOptional(c.Grpc.UserAddr, "user")
	orderConn := dialOptional(c.Grpc.OrderAddr, "order")

	tx := infra.NewTxManager(db)
	conversations := persistence.NewConversationRepository(tx)
	turns := persistence.NewConversationTurnRepository(tx)
	runs := persistence.NewAgentRunRepository(tx)
	preferences := persistence.NewUserPreferenceRepository(tx)

	memoryManager := newMemoryManager(c, preferences, programClient)
	ports := newMemoryPorts(c.Memory.Enabled, memoryManager)

	searchTool, err := newSearchProgramsTool(c, rdb, programClient, programClient,
		optionalClients(userConn, orderConn), ports.Reader)
	if err != nil {
		return nil, err
	}
	runner, err := newAgentRunner(c, searchTool, ports)
	if err != nil {
		return nil, err
	}
	logx.Infof("[assistant] 对话模型已就绪，工具集: %s", toolNames(searchTool, ports))

	registry := logic.NewRunRegistry(storage.NewRedisAbortSignal(rdb))
	// 订阅跨实例中止信号；订阅失败只记录日志，不阻断启动
	go func() {
		if err := registry.Subscribe(context.Background()); err != nil {
			logx.Errorf("[assistant] 订阅中止信号失败: %v", err)
		}
	}()

	assistantLogic := logic.NewAssistantLogic(conversations, turns, runs, registry, runner,
		ports.Reader, preferences, c.Conversation.LeaseTTL, c.Conversation.TouchInterval,
		c.History.HistoryRounds, utils.GenerateUUIDWithoutHyphen(), time.Now, utils.GenerateUUIDWithoutHyphen,
	)

	assistantService := handler.NewAssistantService(assistantLogic)
	httpSrv := infra.NewHTTPServer(c.Http, func(server *rest.Server) {
		server.Use(handler.IdentityMiddleware)
		api.RegisterHandlers(server, assistantService)
	})
	logx.Infof("[assistant] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	components := []infra.LifecycleComponent{infra.CloserComponent(rdb), infra.SqlCloser(db)}
	components = append(components, infra.CloserComponent(programConn))
	if userConn != nil {
		components = append(components, infra.CloserComponent(userConn))
	}
	if orderConn != nil {
		components = append(components, infra.CloserComponent(orderConn))
	}
	server := infra.NewServer(httpSrv, nil, components...)

	return server, nil
}

// optionalClients 把可选连接装配为行为信号端口，连接缺失时对应端口为 nil（该路降级）
func optionalClients(userConn, orderConn *grpc.ClientConn) *signalClients {
	clients := &signalClients{}
	if userConn != nil {
		clients.wishlist = rpc.NewWishlistClientFromConn(userConn)
	}
	if orderConn != nil {
		clients.watchHistory = rpc.NewWatchHistoryClientFromConn(orderConn)
	}
	return clients
}

// signalClients 行为信号两路可选端口
type signalClients struct {
	wishlist     adapter.WishlistClient
	watchHistory adapter.WatchHistoryClient
}

// dialOptional 建立可降级连接：地址为空或连接失败只记录日志并返回 nil
func dialOptional(addr, name string) *grpc.ClientConn {
	if addr == "" {
		logx.Infof("[assistant] 未配置 %s 服务地址，对应信号按不可用降级", name)
		return nil
	}
	conn, err := infra.DialGrpc(addr)
	if err != nil {
		logx.Errorf("[assistant] 连接 %s 服务失败，对应信号按不可用降级: %v", name, err)
		return nil
	}
	return conn
}

// memoryPorts 记忆链路的四处开关：注入、读取、写入与遗忘工具；关闭时四处均为 nil
type memoryPorts struct {
	Reader   memory.PreferenceReader
	Manager  memory.PreferenceWriter
	Remember *tools.RememberPreferenceTool
	Forget   *tools.ForgetPreferenceTool
}

// newMemoryPorts 按 Memory.Enabled 装配记忆端口，关闭时四处开关同时失效
func newMemoryPorts(enabled bool, manager *memory.Manager) *memoryPorts {
	ports := &memoryPorts{}
	if !enabled || manager == nil {
		return ports
	}
	ports.Reader = manager
	ports.Manager = manager
	ports.Remember = tools.NewRememberPreferenceTool(manager)
	ports.Forget = tools.NewForgetPreferenceTool(manager)
	return ports
}

// newMemoryManager 构造记忆管理器；关闭记忆时返回 nil，读写端口同时降级；
// 归一端口为 nil 时写入保留原值
func newMemoryManager(c *config.Config, preferences adapter.UserPreferenceRepository,
	normalizer adapter.TagNormalizer) *memory.Manager {
	if !c.Memory.Enabled {
		return nil
	}
	return memory.NewManager(preferences, normalizer, nil)
}

// agentToolNames 返回注册到运行器的工具名，记忆关闭时不注册两个记忆工具
func agentToolNames(searchTool *tools.SearchProgramsTool, ports *memoryPorts) []string {
	names := []string{searchTool.Name()}
	if ports != nil && ports.Remember != nil {
		names = append(names, ports.Remember.Name())
	}
	if ports != nil && ports.Forget != nil {
		names = append(names, ports.Forget.Name())
	}
	return names
}

// toolNames 返回实际注册的工具名，用于启动日志
func toolNames(searchTool *tools.SearchProgramsTool, ports *memoryPorts) string {
	return strings.Join(agentToolNames(searchTool, ports), ", ")
}

// parseRankWeights 校验权重并转为领域权重，负数即报错
func parseRankWeights(conf *config.RankConf) (*search.RankWeights, error) {
	weights := &search.RankWeights{}
	fields := []struct {
		name  string
		value common.Decimal
		dest  *common.Decimal
	}{
		{"Rank.Relevance", conf.Relevance, &weights.Relevance},
		{"Rank.Wishlist", conf.Wishlist, &weights.Favorite},
		{"Rank.History", conf.History, &weights.History},
		{"Rank.Preference", conf.Preference, &weights.Preference},
		{"Rank.Availability", conf.Availability, &weights.Availability},
		{"Rank.Timing", conf.Timing, &weights.Timing},
		{"Rank.Repeat", conf.Repeat, &weights.Repeat},
	}
	for _, field := range fields {
		if field.value.IsNegative() {
			return nil, fmt.Errorf("assistant 配置非法: %s 不能为负", field.name)
		}
		*field.dest = field.value
	}
	return weights, nil
}

// newSearchProgramsTool 装配 search_programs 工具：管理器收口检索流水线，工具只依赖端口；
// 解析开关关闭时不注入归一端口，行为与未接入解析前一致
func newSearchProgramsTool(c *config.Config, rdb *redis.Client, programs adapter.ProgramQueryClient,
	normalizer adapter.TagNormalizer, clients *signalClients,
	memoryReader memory.PreferenceReader) (*tools.SearchProgramsTool, error) {
	if clients == nil {
		clients = &signalClients{}
	}
	if !c.Search.NormalizeEnabled {
		normalizer = nil
	}
	weights, err := parseRankWeights(&c.Rank)
	if err != nil {
		return nil, err
	}
	now := time.Now
	signalCache := storage.NewSignalCache(rdb, c.Behavior.CacheTTL)
	loader := search.NewSignalLoader(clients.wishlist, clients.watchHistory, programs,
		signalCache, c.Behavior.Limit, c.Behavior.MaxLimit, 0)
	store := storage.NewAppliedSpecStore(rdb, 30*time.Minute)
	orchestrator := search.NewOrchestrator(programs, loader, store, memoryReader, normalizer, weights, now,
		c.Relax.DateWidenDays, c.Relax.MetroCities, c.Search.Limit, c.Search.MaxLimit, c.Search.MinResults)
	return tools.NewSearchProgramsTool(orchestrator), nil
}

// newAgentRunner 构造治理链后的对话模型与真实单轮运行器，记忆关闭时不注册两个记忆工具
func newAgentRunner(c *config.Config, searchTool *tools.SearchProgramsTool, ports *memoryPorts) (adapter.AgentRunner, error) {
	chatModel, err := llm.NewChatModel(context.Background(), c.LLM)
	if err != nil {
		return nil, fmt.Errorf("构造对话模型失败: %w", err)
	}
	opts := []common.Option{
		agent.WithTools[tools.SearchProgramsInput, tools.SearchProgramsOutput](searchTool),
	}
	if ports != nil {
		if ports.Remember != nil {
			opts = append(opts, agent.WithTools[tools.RememberPreferenceInput, tools.RememberPreferenceOutput](ports.Remember))
		}
		if ports.Forget != nil {
			opts = append(opts, agent.WithTools[tools.ForgetPreferenceInput, tools.ForgetPreferenceOutput](ports.Forget))
		}
	}
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       chatModel,
		Instruction: agent.SystemPrompt(),
		MaxStep:     c.Agent.MaxStep,
	}, opts...)
	if err != nil {
		return nil, fmt.Errorf("构造单轮运行器失败: %w", err)
	}
	return runner, nil
}
