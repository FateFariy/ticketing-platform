// Package integration 承载跨层装配的集成用例：真实运行器 + 领域编排 + 内存仓储
package integration

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	assistantlogic "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/agent"
)

// lifecycleEmitter 记录整轮帧序的发射口
type lifecycleEmitter struct {
	mu   sync.Mutex
	list []vo.Event
}

var _ adapter.Emitter = (*lifecycleEmitter)(nil)

func (e *lifecycleEmitter) Emit(_ context.Context, event vo.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, event)
	return nil
}

// names 返回按序记录的帧名
func (e *lifecycleEmitter) names() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	names := make([]string, 0, len(e.list))
	for _, event := range e.list {
		names = append(names, event.Name())
	}
	return names
}

// count 统计指定帧名出现次数
func (e *lifecycleEmitter) count(name string) int {
	count := 0
	for _, n := range e.names() {
		if n == name {
			count++
		}
	}
	return count
}

// lifecycleConversationRepo 会话内存仓储
type lifecycleConversationRepo struct {
	mu   sync.Mutex
	data map[string]*entity.Conversation
}

var _ adapter.ConversationRepository = (*lifecycleConversationRepo)(nil)

func newLifecycleConversationRepo() *lifecycleConversationRepo {
	return &lifecycleConversationRepo{data: make(map[string]*entity.Conversation)}
}

func (r *lifecycleConversationRepo) SelectConversationByUser(_ context.Context, userId int64) (*entity.Conversation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, conv := range r.data {
		if conv.UserId == userId {
			return conv, nil
		}
	}
	return nil, errorx.ErrRunNotFound
}

func (r *lifecycleConversationRepo) InsertConversation(_ context.Context, conversation *entity.Conversation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, conv := range r.data {
		if conv.UserId == conversation.UserId {
			return nil
		}
	}
	r.data[conversation.ConversationId] = conversation
	return nil
}

func (r *lifecycleConversationRepo) UpdateConversationClaim(_ context.Context, conversation *entity.Conversation) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[conversation.ConversationId] = conversation
	return 1, nil
}

func (r *lifecycleConversationRepo) UpdateConversationLease(_ context.Context, _ string, _ string, _ time.Time) (int64, error) {
	return 1, nil
}

func (r *lifecycleConversationRepo) DeleteConversationClaim(_ context.Context, conversationId, _ string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if conv, ok := r.data[conversationId]; ok {
		conv.ClaimedBy = nil
		conv.ClaimedAt = nil
		conv.ClaimExpireAt = nil
	}
	return 1, nil
}

// lifecycleTurnRepo 会话轮次内存仓储，列表按写入顺序倒序返回
type lifecycleTurnRepo struct {
	mu   sync.Mutex
	data map[string][]*entity.ConversationTurn
}

var _ adapter.ConversationTurnRepository = (*lifecycleTurnRepo)(nil)

func newLifecycleTurnRepo() *lifecycleTurnRepo {
	return &lifecycleTurnRepo{data: make(map[string][]*entity.ConversationTurn)}
}

func (r *lifecycleTurnRepo) InsertTurn(_ context.Context, turn *entity.ConversationTurn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *turn
	if clone.CreatedAt.IsZero() {
		clone.CreatedAt = time.Now()
	}
	r.data[clone.ConversationId] = append(r.data[clone.ConversationId], &clone)
	return nil
}

func (r *lifecycleTurnRepo) UpdateTurnAnswer(_ context.Context, conversationId, turnId, answer string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, turn := range r.data[conversationId] {
		if turn.TurnId == turnId {
			turn.Answer = answer
			return nil
		}
	}
	return nil
}

func (r *lifecycleTurnRepo) ListTurnByUser(_ context.Context, userId int64, limit int, since time.Time) ([]*entity.ConversationTurn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]*entity.ConversationTurn, 0)
	if limit <= 0 {
		return result, nil
	}
	for _, all := range r.data {
		for _, turn := range all {
			if turn.UserId != userId || turn.CreatedAt.Before(since) {
				continue
			}
			clone := *turn
			result = append(result, &clone)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (r *lifecycleTurnRepo) DeleteTurnsBefore(_ context.Context, userId int64, since time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var rows int64
	for id, all := range r.data {
		kept := make([]*entity.ConversationTurn, 0, len(all))
		for _, turn := range all {
			if turn.UserId == userId && turn.CreatedAt.Before(since) {
				rows++
				continue
			}
			kept = append(kept, turn)
		}
		r.data[id] = kept
	}
	return rows, nil
}

// snapshot 返回按写入顺序排列的轮次
func (r *lifecycleTurnRepo) snapshot(conversationId string) []*entity.ConversationTurn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*entity.ConversationTurn(nil), r.data[conversationId]...)
}

// lifecycleRunRepo 轮次内存仓储
type lifecycleRunRepo struct {
	mu   sync.Mutex
	data map[string]*entity.AgentRun
}

var _ adapter.AgentRunRepository = (*lifecycleRunRepo)(nil)

func newLifecycleRunRepo() *lifecycleRunRepo {
	return &lifecycleRunRepo{data: make(map[string]*entity.AgentRun)}
}

func (r *lifecycleRunRepo) UpsertAgentRun(_ context.Context, run *entity.AgentRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := *run
	r.data[run.RunId] = &stored
	return nil
}

func (r *lifecycleRunRepo) SelectAgentRunById(_ context.Context, userId int64, runId string) (*entity.AgentRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.data[runId]
	if !ok || run.UserId != userId {
		return nil, fmt.Errorf("轮次不存在")
	}
	return run, nil
}

func (r *lifecycleRunRepo) UpdateAgentRunTerminal(_ context.Context, run *entity.AgentRun) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.data[run.RunId]
	if !ok || current.Status != enum.RunStatusRunning {
		return 0, nil
	}
	stored := *run
	r.data[run.RunId] = &stored
	return 1, nil
}

func (r *lifecycleRunRepo) UpdateAgentRunPartial(_ context.Context, run *entity.AgentRun) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.data[run.RunId]
	if !ok || current.Status != enum.RunStatusCancelled || current.FinalText != nil {
		return 0, nil
	}
	current.FinalText = run.FinalText
	current.Steps = run.Steps
	return 1, nil
}

// last 返回最后写入的轮次
func (r *lifecycleRunRepo) last() *entity.AgentRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, run := range r.data {
		return run
	}
	return nil
}

// lifecycleAbortSignal 中止信号空实现
type lifecycleAbortSignal struct{}

var _ adapter.AbortSignal = (*lifecycleAbortSignal)(nil)

func (lifecycleAbortSignal) Publish(context.Context, string) error { return nil }

func (lifecycleAbortSignal) Subscribe(context.Context, func(string)) error { return nil }

type lifecycleToolIn struct {
	Q string `json:"q"`
}

type lifecycleToolOut struct {
	Echo string `json:"echo"`
}

// lifecycleStubTool 领域桩工具
type lifecycleStubTool struct {
	calls int32
}

var _ tools.Tool[lifecycleToolIn, lifecycleToolOut] = (*lifecycleStubTool)(nil)

func (t *lifecycleStubTool) Name() string { return "lifecycle_stub" }

func (t *lifecycleStubTool) Description() string { return "回显入参" }

func (t *lifecycleStubTool) Invoke(_ context.Context, in *lifecycleToolIn) (*tools.ToolOutput, error) {
	atomic.AddInt32(&t.calls, 1)
	return tools.NewToolOutput(&vo.SearchProgramsResult{
		ToolPayload:  vo.ToolPayload{Tool: t.Name()},
		ProgramCards: []*vo.ProgramCard{{ProgramCardBase: &vo.ProgramCardBase{ProgramId: 1, Title: in.Q}}},
	})
}

// lifecycleModel 假模型：第一步文本 + 工具调用，第二步终答
type lifecycleModel struct {
	mu   sync.Mutex
	step int
}

var _ model.BaseModel[*schema.Message] = (*lifecycleModel)(nil)

func (m *lifecycleModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, fmt.Errorf("仅使用流式")
}

func (m *lifecycleModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.step++
	step := m.step
	m.mu.Unlock()

	stream, writer := schema.Pipe[*schema.Message](8)
	go func() {
		defer writer.Close()
		if step > 1 {
			writer.Send(schema.AssistantMessage("终答。", nil), nil)
			return
		}
		writer.Send(schema.AssistantMessage("我先查。", nil), nil)
		index := 0
		writer.Send(&schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				Index:    &index,
				ID:       "call_1",
				Type:     "function",
				Function: schema.FunctionCall{Name: "lifecycle_stub", Arguments: `{"q":"abc"}`},
			}},
		}, nil)
	}()
	return stream, nil
}

// lifecycleFixture 生命周期用例装配
type lifecycleFixture struct {
	logic  assistantlogic.AssistantLogic
	frames *lifecycleEmitter
	turns  *lifecycleTurnRepo
	runs   *lifecycleRunRepo
}

// newLifecycleFixture 组装真实运行器与内存仓储
func newLifecycleFixture(t *testing.T) *lifecycleFixture {
	t.Helper()
	turns := newLifecycleTurnRepo()
	runs := newLifecycleRunRepo()
	stub := &lifecycleStubTool{}
	bridged, err := agent.NewBridgeTool[lifecycleToolIn, lifecycleToolOut](stub)
	if err != nil {
		t.Fatalf("构造桥接工具失败: %v", err)
	}
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       &lifecycleModel{},
		Instruction: "系统提示",
		MaxStep:     6,
		NewId:       func() string { return "msg_lifecycle" },
		Tools:       []tool.BaseTool{bridged},
	})
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}

	var counter int64
	logic := assistantlogic.NewAssistantLogic(
		newLifecycleConversationRepo(),
		turns,
		runs,
		assistantlogic.NewRunRegistry(lifecycleAbortSignal{}),
		runner,
		nil,
		nil,
		time.Minute,
		time.Second,
		0,
		72*time.Hour,
		30*time.Minute,
		nil,
		"owner-1",
		time.Now,
		func() string { return fmt.Sprintf("id-%d", atomic.AddInt64(&counter, 1)) },
	)
	return &lifecycleFixture{
		logic:  logic,
		frames: &lifecycleEmitter{},
		turns:  turns,
		runs:   runs,
	}
}

// TestLifecycleFrameOrder 真实运行器下的 A2 生命周期帧序
func TestLifecycleFrameOrder(t *testing.T) {
	fixture := newLifecycleFixture(t)

	if err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "帮我找演出"); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	names := fixture.frames.names()
	if len(names) < 4 {
		t.Fatalf("帧数不足: %v", names)
	}
	if names[0] != "RUN_STARTED" || names[1] != "STATE_SNAPSHOT" {
		t.Fatalf("首帧必须为 RUN_STARTED → STATE_SNAPSHOT，实际: %v", names)
	}
	terminal := names[len(names)-1]
	if terminal != "RUN_FINISHED" && terminal != "RUN_ERROR" {
		t.Fatalf("最后一帧必须是收口帧，实际: %v", names)
	}
	if got := fixture.frames.count("RUN_FINISHED") + fixture.frames.count("RUN_ERROR"); got != 1 {
		t.Fatalf("收口帧必须唯一，实际 %d 个: %v", got, names)
	}
	if terminal != "RUN_FINISHED" {
		t.Fatalf("正常生成应收口为 RUN_FINISHED，实际: %v", names)
	}

	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusFinished {
		t.Fatalf("轮次终态必须为 finished，实际: %+v", run)
	}
	if run.FinalText == nil || *run.FinalText != "我先查。终答。" {
		t.Fatalf("终答不一致: %+v", run.FinalText)
	}
	if run.Steps != 2 {
		t.Fatalf("步数必须为实际模型调用次数 2，实际 %d", run.Steps)
	}
	if fixture.frames.count("TEXT_MESSAGE_START") != 1 || fixture.frames.count("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("一轮只允许一条文本消息，实际: %v", names)
	}
	if fixture.frames.count("CUSTOM") != 1 {
		t.Fatalf("工具结果帧缺失，实际: %v", names)
	}

	list := fixture.turns.snapshot(run.ConversationId)
	if len(list) != 1 {
		t.Fatalf("期望一轮问答，实际 %d 轮", len(list))
	}
	if list[0].Question != "帮我找演出" || list[0].Answer != "我先查。终答。" {
		t.Fatalf("问答对与终答不一致: %+v", list[0])
	}
}
