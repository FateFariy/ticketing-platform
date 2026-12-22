package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/auth/tokenstore"
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	cachepkg "github.com/swiftbit/ticketing-platform/pkg/infra/cache"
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
	// 鉴权密钥非法时拒绝启动，避免带病运行到首请求才暴露
	if err := auth.ValidateSecret(c.Auth.Secret); err != nil {
		return nil, fmt.Errorf("鉴权密钥配置非法: %w", err)
	}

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

	searchTool, err := newSearchProgramsTool(c, programClient, programClient, optionalClients(userConn, orderConn), ports.Reader)
	if err != nil {
		return nil, err
	}
	detailTool := tools.NewGetProgramDetailTool(programClient)
	runner, err := newAgentRunner(c, searchTool, detailTool, ports)
	if err != nil {
		return nil, err
	}
	logx.Infof("[assistant] 对话模型已就绪，工具集: %s", strings.Join(agentToolNames(searchTool, detailTool, ports), ", "))

	registry := logic.NewRunRegistry(storage.NewRedisAbortSignal(rdb))
	// 订阅跨实例中止信号；订阅失败只记录日志，不阻断启动
	go func() {
		if err := registry.Subscribe(context.Background()); err != nil {
			logx.Errorf("[assistant] 订阅中止信号失败: %v", err)
		}
	}()

	workingMemoryStore := storage.NewWorkingMemoryStore(rdb, c.Conversation.WorkingMemoryTTL, c.Conversation.WorkingMemoryMaxIds)
	assistantLogic := logic.NewAssistantLogic(conversations, turns, runs, registry, runner,
		ports.Reader, preferences, c.Conversation.LeaseTTL, c.Conversation.TouchInterval,
		c.History.HistoryRounds, c.Conversation.RetentionWindow, c.History.InjectWindow, workingMemoryStore,
		utils.GenerateUUIDWithoutHyphen(), time.Now, utils.GenerateUUIDWithoutHyphen,
	)

	assistantService := handler.NewAssistantService(assistantLogic)
	tokenValidator := tokenstore.NewValidator(tokenstore.NewRedisStore(rdb))
	authMiddleware := rest.Middleware(auth.Middleware(c.Auth.Secret, auth.WithTokenValidator(tokenValidator)))
	httpSrv := infra.NewHTTPServer(c.Http, func(server *rest.Server) {
		api.RegisterHandlers(server, assistantService, authMiddleware)
	})
	logx.Infof("[assistant] HTTP 监听地址: %s:%d", c.Http.Host, c.Http.Port)

	// 聚合生命周期组件：进程退出时按逆序关闭各组件
	components := []infra.LifecycleComponent{
		infra.CloserComponent(rdb),
		infra.SqlCloser(db),
		infra.CloserComponent(programConn),
		infra.CloserComponent(userConn),
		infra.CloserComponent(orderConn),
	}
	server := infra.NewServer(httpSrv, nil, components...)

	return server, nil
}

// optionalClients 把可选连接收拢为两路信号来源连接，缺失时对应字段为 nil（该路降级）
func optionalClients(userConn, orderConn *grpc.ClientConn) *signalConns {
	return &signalConns{user: userConn, order: orderConn}
}

// signalConns 行为信号两路可选连接
type signalConns struct {
	user  *grpc.ClientConn
	order *grpc.ClientConn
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
func agentToolNames(searchTool *tools.SearchProgramsTool, detailTool *tools.GetProgramDetailTool,
	ports *memoryPorts) []string {
	names := []string{searchTool.Name(), detailTool.Name()}
	if ports != nil && ports.Remember != nil {
		names = append(names, ports.Remember.Name())
	}
	if ports != nil && ports.Forget != nil {
		names = append(names, ports.Forget.Name())
	}
	return names
}

// newSearchProgramsTool 装配 search_programs 工具：管理器收口检索流水线，工具只依赖端口；
// 解析开关关闭时不注入归一端口，行为与未接入解析前一致
func newSearchProgramsTool(c *config.Config, programs adapter.ProgramQueryClient, normalizer adapter.TagNormalizer,
	conns *signalConns, memoryReader memory.PreferenceReader) (*tools.SearchProgramsTool, error) {
	if conns == nil {
		conns = &signalConns{}
	}
	if !c.Search.NormalizeEnabled {
		normalizer = nil
	}
	weights := &search.RankWeights{
		Availability: c.Rank.Availability,
		Favorite:     c.Rank.Favorite,
		History:      c.Rank.History,
		Preference:   c.Rank.Preference,
		Relevance:    c.Rank.Relevance,
		Repeat:       c.Rank.Repeat,
		Timing:       c.Rank.Timing,
	}
	now := time.Now
	cacheClient, err := cachepkg.New(c.Redis, cachepkg.Options{
		Name:   "assistant-signal-cache",
		Expiry: c.Behavior.CacheTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("初始化行为信号缓存失败: %w", err)
	}
	limit := c.Behavior.Limit
	if c.Behavior.MaxLimit > 0 && limit > c.Behavior.MaxLimit {
		limit = c.Behavior.MaxLimit
	}
	var favorite adapter.FavoriteSignalSource
	if conns.user != nil {
		favorite = rpc.NewCachedFavoriteSignalSource(conns.user, programs, limit, cacheClient)
	}
	var watch adapter.WatchSignalSource
	if conns.order != nil {
		watch = rpc.NewCachedWatchSignalSource(conns.order, programs, limit, cacheClient)
	}
	loader := search.NewSignalLoader(favorite, watch, 0)
	orchestrator := search.NewOrchestrator(programs, loader, memoryReader, normalizer, weights, now,
		c.Relax.DateWidenDays, c.Relax.HotCities, c.Search.Limit, c.Search.MaxLimit, c.Search.MinResults)
	return tools.NewSearchProgramsTool(orchestrator), nil
}

// newAgentRunner 构造治理链后的对话模型与真实单轮运行器，记忆关闭时不注册两个记忆工具
func newAgentRunner(c *config.Config, searchTool *tools.SearchProgramsTool,
	detailTool *tools.GetProgramDetailTool, ports *memoryPorts) (adapter.AgentRunner, error) {
	chatModel, err := llm.NewChatModel(context.Background(), c.LLM)
	if err != nil {
		return nil, fmt.Errorf("构造对话模型失败: %w", err)
	}
	opts := []common.Option{
		agent.WithTools[tools.SearchProgramsInput, tools.SearchProgramsOutput](searchTool),
		agent.WithTools[tools.ProgramDetailInput, tools.ProgramDetailOutput](detailTool),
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
