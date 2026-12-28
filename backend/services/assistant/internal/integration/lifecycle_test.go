// Package integration 承载跨层装配的集成用例：真实运行器 + 领域编排 + 内存仓储
package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	assistantlogic "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/agent"
)

const (
	lifecycleClaimTakenMessage = "执行权已被接管"      // 续租失权提示
	lifecycleRunFailedMessage  = "本轮执行失败，请稍后重试" // 生成失败提示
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

// events 返回按序记录的帧副本
func (e *lifecycleEmitter) events() []vo.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]vo.Event(nil), e.list...)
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

// indexOf 返回首个命中帧名的下标，未命中返回 -1
func (e *lifecycleEmitter) indexOf(name string) int {
	for i, n := range e.names() {
		if n == name {
			return i
		}
	}
	return -1
}

// cloneLifecycleConversation 深拷贝会话实体，避免仓储内外共享指针
func cloneLifecycleConversation(conversation *entity.Conversation) *entity.Conversation {
	clone := *conversation
	if conversation.ClaimedBy != nil {
		clone.ClaimedBy = utils.Pointer(*conversation.ClaimedBy)
	}
	if conversation.ClaimedAt != nil {
		clone.ClaimedAt = utils.Pointer(*conversation.ClaimedAt)
	}
	if conversation.ClaimExpireAt != nil {
		clone.ClaimExpireAt = utils.Pointer(*conversation.ClaimExpireAt)
	}
	return &clone
}

// lifecycleConversationRepo 会话内存仓储，按行数模拟抢占与续租的条件更新
type lifecycleConversationRepo struct {
	mu           sync.Mutex
	data         map[string]*entity.Conversation
	leaseRows    int64
	leaseRowsSet bool
	claimCalls   int
	leaseCalls   int
	deleteCalls  int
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
			return cloneLifecycleConversation(conv), nil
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
	r.data[conversation.ConversationId] = cloneLifecycleConversation(conversation)
	return nil
}

func (r *lifecycleConversationRepo) UpdateConversationClaim(_ context.Context, conversation *entity.Conversation) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.claimCalls++
	current, ok := r.data[conversation.ConversationId]
	if ok && current.ClaimedBy != nil && current.ClaimExpireAt != nil && conversation.ClaimedAt != nil &&
		current.ClaimExpireAt.After(*conversation.ClaimedAt) {
		return 0, nil
	}
	r.data[conversation.ConversationId] = cloneLifecycleConversation(conversation)
	return 1, nil
}

func (r *lifecycleConversationRepo) UpdateConversationLease(_ context.Context, conversationId, owner string, leaseExpireAt time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.leaseCalls++
	if r.leaseRowsSet {
		return r.leaseRows, nil
	}
	conv, ok := r.data[conversationId]
	if !ok || conv.ClaimedBy == nil || *conv.ClaimedBy != owner {
		return 0, nil
	}
	conv.ClaimExpireAt = utils.Pointer(leaseExpireAt)
	return 1, nil
}

func (r *lifecycleConversationRepo) DeleteConversationClaim(_ context.Context, conversationId, owner string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deleteCalls++
	conv, ok := r.data[conversationId]
	if !ok || conv.ClaimedBy == nil || (owner != "" && *conv.ClaimedBy != owner) {
		return 0, nil
	}
	conv.ClaimedBy = nil
	conv.ClaimedAt = nil
	conv.ClaimExpireAt = nil
	return 1, nil
}

// seed 预置会话记录
func (r *lifecycleConversationRepo) seed(conversation *entity.Conversation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data[conversation.ConversationId] = cloneLifecycleConversation(conversation)
}

// countForUser 返回指定用户当前会话数
func (r *lifecycleConversationRepo) countForUser(userId int64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, conv := range r.data {
		if conv.UserId == userId {
			count++
		}
	}
	return count
}

// claimCallsSnapshot 返回抢占写入调用次数
func (r *lifecycleConversationRepo) claimCallsSnapshot() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.claimCalls
}

// deleteCallsSnapshot 返回释放执行权调用次数
func (r *lifecycleConversationRepo) deleteCallsSnapshot() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deleteCalls
}

// setLeaseRows 强制续租返回受影响行数
func (r *lifecycleConversationRepo) setLeaseRows(rows int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.leaseRowsSet = true
	r.leaseRows = rows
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

func (r *lifecycleTurnRepo) UpdateTurnContent(_ context.Context, updated *entity.ConversationTurn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, turn := range r.data[updated.ConversationId] {
		if turn.TurnId == updated.TurnId {
			turn.Answer = updated.Answer
			turn.ProgramCards = utils.CloneNonNil(updated.ProgramCards)
			turn.CardMarkers = utils.CloneNonNil(updated.CardMarkers)
			turn.ExecutionTrace = utils.CloneNonNil(updated.ExecutionTrace)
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

// seed 预置轮次记录
func (r *lifecycleTurnRepo) seed(turns ...*entity.ConversationTurn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, turn := range turns {
		clone := *turn
		r.data[clone.ConversationId] = append(r.data[clone.ConversationId], &clone)
	}
}

// snapshot 返回按写入顺序排列的轮次
func (r *lifecycleTurnRepo) snapshot(conversationId string) []*entity.ConversationTurn {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*entity.ConversationTurn(nil), r.data[conversationId]...)
}

// allQuestions 返回指定用户全部轮次提问，用于断言留存清理结果
func (r *lifecycleTurnRepo) allQuestions(userId int64) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	questions := make([]string, 0)
	for _, all := range r.data {
		for _, turn := range all {
			if turn.UserId == userId {
				questions = append(questions, turn.Question)
			}
		}
	}
	return questions
}

// cloneLifecycleRun 深拷贝轮次实体
func cloneLifecycleRun(run *entity.AgentRun) *entity.AgentRun {
	clone := *run
	if run.FinalText != nil {
		clone.FinalText = utils.Pointer(*run.FinalText)
	}
	if run.FinishedAt != nil {
		clone.FinishedAt = utils.Pointer(*run.FinishedAt)
	}
	return &clone
}

// lifecycleRunRepo 轮次内存仓储
type lifecycleRunRepo struct {
	mu               sync.Mutex
	data             map[string]*entity.AgentRun
	lastRunId        string
	upsertCalls      int
	terminalCalls    int
	terminalCtxErr   error
	terminalCtxReady bool
}

var _ adapter.AgentRunRepository = (*lifecycleRunRepo)(nil)

func newLifecycleRunRepo() *lifecycleRunRepo {
	return &lifecycleRunRepo{data: make(map[string]*entity.AgentRun)}
}

func (r *lifecycleRunRepo) UpsertAgentRun(_ context.Context, run *entity.AgentRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.upsertCalls++
	r.data[run.RunId] = cloneLifecycleRun(run)
	r.lastRunId = run.RunId
	return nil
}

func (r *lifecycleRunRepo) SelectAgentRunById(_ context.Context, userId int64, runId string) (*entity.AgentRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.data[runId]
	if !ok || run.UserId != userId {
		return nil, errorx.ErrRunNotFound
	}
	return cloneLifecycleRun(run), nil
}

func (r *lifecycleRunRepo) UpdateAgentRunTerminal(ctx context.Context, run *entity.AgentRun) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.terminalCalls++
	r.terminalCtxErr = ctx.Err()
	r.terminalCtxReady = true
	current, ok := r.data[run.RunId]
	if !ok || current.Status != enum.RunStatusRunning {
		return 0, nil
	}
	r.data[run.RunId] = cloneLifecycleRun(run)
	return 1, nil
}

// last 返回最后写入的轮次副本
func (r *lifecycleRunRepo) last() *entity.AgentRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	if run, ok := r.data[r.lastRunId]; ok {
		return cloneLifecycleRun(run)
	}
	for _, run := range r.data {
		return cloneLifecycleRun(run)
	}
	return nil
}

// upsertCount 返回运行记录写入次数
func (r *lifecycleRunRepo) upsertCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.upsertCalls
}

// terminalCount 返回终态写入尝试次数
func (r *lifecycleRunRepo) terminalCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.terminalCalls
}

// terminalWriteCtxErr 返回最近一次终态写入时的上下文错误，并标记是否已写入
func (r *lifecycleRunRepo) terminalWriteCtxErr() (error, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.terminalCtxErr, r.terminalCtxReady
}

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

// lifecycleFailingModel 每次模型调用都返回错误的假模型
type lifecycleFailingModel struct{}

var _ model.BaseModel[*schema.Message] = (*lifecycleFailingModel)(nil)

func (m *lifecycleFailingModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("模型服务不可用")
}

func (m *lifecycleFailingModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("模型服务不可用")
}

// lifecycleCapturingModel 记录每次模型入参消息并回放终答的假模型
type lifecycleCapturingModel struct {
	mu       sync.Mutex
	messages [][]*schema.Message
}

var _ model.BaseModel[*schema.Message] = (*lifecycleCapturingModel)(nil)

func (m *lifecycleCapturingModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("仅使用流式")
}

func (m *lifecycleCapturingModel) Stream(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	cloned := make([]*schema.Message, len(input))
	for i, message := range input {
		copyMessage := *message
		cloned[i] = &copyMessage
	}
	m.messages = append(m.messages, cloned)
	m.mu.Unlock()

	stream, writer := schema.Pipe[*schema.Message](4)
	go func() {
		defer writer.Close()
		writer.Send(schema.AssistantMessage("历史已注入", nil), nil)
	}()
	return stream, nil
}

// lastMessages 返回最近一次模型调用的入参消息
func (m *lifecycleCapturingModel) lastMessages() []*schema.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.messages) == 0 {
		return nil
	}
	return append([]*schema.Message(nil), m.messages[len(m.messages)-1]...)
}

// lifecycleScriptedRunner 生成端口替身：可回放文本、阻塞等待取消或直接返回错误
type lifecycleScriptedRunner struct {
	mu        sync.Mutex
	text      string
	err       error
	steps     int32
	block     bool
	started   chan struct{}
	release   chan struct{}
	startOnce sync.Once
	onRun     func(context.Context)
	calls     int
	input     *vo.RunInput
}

var _ adapter.AgentRunner = (*lifecycleScriptedRunner)(nil)

func (r *lifecycleScriptedRunner) AgentRun(ctx context.Context, in *vo.RunInput, emit adapter.Emitter) (*vo.RunResult, error) {
	r.mu.Lock()
	r.calls++
	r.input = in
	text := r.text
	steps := r.steps
	runErr := r.err
	block := r.block
	started := r.started
	release := r.release
	onRun := r.onRun
	r.mu.Unlock()

	if onRun != nil {
		onRun(ctx)
	}
	if text != "" {
		_ = emit.Emit(ctx, vo.NewTextMessageStart("msg-scripted"))
		_ = emit.Emit(ctx, vo.NewTextMessageContent("msg-scripted", text))
		_ = emit.Emit(ctx, vo.NewTextMessageEnd("msg-scripted"))
	}
	if block {
		r.startOnce.Do(func() {
			if started != nil {
				close(started)
			}
		})
		if release != nil {
			select {
			case <-release:
			case <-ctx.Done():
				return &vo.RunResult{FinalText: text, Steps: steps}, ctx.Err()
			}
		} else {
			<-ctx.Done()
			return &vo.RunResult{FinalText: text, Steps: steps}, ctx.Err()
		}
	}
	result := &vo.RunResult{FinalText: text, Steps: steps}
	if runErr != nil {
		return result, runErr
	}
	return result, nil
}

// callCount 返回生成调用次数
func (r *lifecycleScriptedRunner) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

// lifecycleFixture 生命周期用例装配
type lifecycleFixture struct {
	logic         assistantlogic.AssistantLogic
	frames        *lifecycleEmitter
	turns         *lifecycleTurnRepo
	runs          *lifecycleRunRepo
	conv          *lifecycleConversationRepo
	workingMemory *memoryE2EWorkingMemory
	now           func() time.Time
	owner         string
	idSeq         int64
}

// nextId 生成递增标识
func (f *lifecycleFixture) nextId() string {
	return fmt.Sprintf("id-%d", atomic.AddInt64(&f.idSeq, 1))
}

// rebuildLogic 按当前夹具依赖与指定配置重建领域逻辑入口
func (f *lifecycleFixture) rebuildLogic(runner adapter.AgentRunner, touchInterval time.Duration,
	historyTurns int, retentionWindow, injectWindow time.Duration) {
	f.logic = assistantlogic.NewAssistantLogic(
		f.conv,
		f.turns,
		f.runs,
		runner,
		nil,
		nil,
		time.Minute,
		touchInterval,
		historyTurns,
		retentionWindow,
		injectWindow,
		f.workingMemory,
		f.owner,
		f.now,
		f.nextId,
	)
}

// newLifecycleFixtureWithRunner 用指定生成端口组装夹具
func newLifecycleFixtureWithRunner(t *testing.T, runner adapter.AgentRunner) *lifecycleFixture {
	t.Helper()
	fixture := &lifecycleFixture{
		frames:        &lifecycleEmitter{},
		turns:         newLifecycleTurnRepo(),
		runs:          newLifecycleRunRepo(),
		conv:          newLifecycleConversationRepo(),
		workingMemory: &memoryE2EWorkingMemory{data: make(map[string]*vo.WorkingMemory)},
		now:           time.Now,
		owner:         "owner-1",
	}
	fixture.rebuildLogic(runner, time.Second, 0, 72*time.Hour, 30*time.Minute)
	return fixture
}

// newLifecycleFixture 组装真实运行器与内存仓储
func newLifecycleFixture(t *testing.T) *lifecycleFixture {
	t.Helper()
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
	return newLifecycleFixtureWithRunner(t, runner)
}

// TestLifecycleFrameOrder 真实运行器下的生命周期帧序与事件形状
func TestLifecycleFrameOrder(t *testing.T) {
	fixture := newLifecycleFixture(t)

	if err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "帮我找演出"); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	names := fixture.frames.names()
	if len(names) < 10 {
		t.Fatalf("帧数不足: %v", names)
	}
	if names[0] != "RUN_STARTED" {
		t.Fatalf("首帧必须为 RUN_STARTED，实际: %v", names)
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
	if fixture.frames.count("CUSTOM") != 0 {
		t.Fatalf("无节目标记时不应出现 CUSTOM 帧，实际: %v", names)
	}

	frames := fixture.frames.events()
	started, ok := frames[0].(*vo.RunStarted)
	if !ok || started.ConversationId == "" || started.RunId == "" {
		t.Fatalf("RUN_STARTED 必须携带 conversationId 与 runId: %+v", frames[0])
	}

	startIdx := fixture.frames.indexOf("TOOL_CALL_START")
	argsIdx := fixture.frames.indexOf("TOOL_CALL_ARGS")
	endIdx := fixture.frames.indexOf("TOOL_CALL_END")
	resultIdx := fixture.frames.indexOf("TOOL_CALL_RESULT")
	if startIdx < 0 || argsIdx != startIdx+1 || endIdx != argsIdx+1 || resultIdx != endIdx+1 {
		t.Fatalf("期望 TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → TOOL_CALL_RESULT，实际: %v", names)
	}
	if fixture.frames.count("TOOL_CALL_START") != 1 || fixture.frames.count("TOOL_CALL_END") != 1 ||
		fixture.frames.count("TOOL_CALL_RESULT") != 1 {
		t.Fatalf("工具帧必须成对且唯一，实际: %v", names)
	}
	toolStart, ok := frames[startIdx].(*vo.ToolCallStart)
	if !ok || toolStart.ToolCallName != "lifecycle_stub" || toolStart.ToolCallId == "" {
		t.Fatalf("TOOL_CALL_START 字段不符: %+v", frames[startIdx])
	}
	toolResult, ok := frames[resultIdx].(*vo.ToolCallResult)
	if !ok || toolResult.ToolCallId != toolStart.ToolCallId {
		t.Fatalf("TOOL_CALL_RESULT 必须与开始帧同 toolCallId: %+v", frames[resultIdx])
	}
	var searched vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(toolResult.Content), &searched); err != nil {
		t.Fatalf("TOOL_CALL_RESULT.content 应为结果 JSON: %v", err)
	}
	if searched.Tool != "lifecycle_stub" || len(searched.ProgramCards) != 1 ||
		searched.ProgramCards[0].ProgramId != 1 || searched.ProgramCards[0].Title != "abc" {
		t.Fatalf("工具结果不符: %+v", searched)
	}
	if names[resultIdx+1] != "TEXT_MESSAGE_CONTENT" {
		t.Fatalf("TOOL_CALL_RESULT 之后应紧接文本增量，实际: %v", names)
	}

	if fixture.frames.count("TEXT_MESSAGE_START") != 1 || fixture.frames.count("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("一轮只允许一条文本消息，实际: %v", names)
	}
	var text strings.Builder
	messageId := ""
	for _, event := range frames {
		if content, ok := event.(*vo.TextMessageContent); ok {
			if messageId == "" {
				messageId = content.MessageId
			}
			if content.MessageId != messageId || messageId == "" {
				t.Fatalf("文本增量 messageId 必须同轮固定: %+v", content)
			}
			text.WriteString(content.Delta)
		}
	}
	if messageId == "" || text.String() != "我先查。终答。" {
		t.Fatalf("文本增量拼接不符: messageId=%q text=%q", messageId, text.String())
	}

	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusFinished {
		t.Fatalf("轮次终态必须为 finished，实际: %+v", run)
	}
	if started.ConversationId != run.ConversationId || started.RunId != run.RunId {
		t.Fatalf("RUN_STARTED 标识与轮次不一致: %+v vs %+v", started, run)
	}
	if run.FinalText == nil || *run.FinalText != "我先查。终答。" {
		t.Fatalf("终答不一致: %+v", run.FinalText)
	}
	if run.Steps != 2 {
		t.Fatalf("步数必须为实际模型调用次数 2，实际 %d", run.Steps)
	}
	list := fixture.turns.snapshot(run.ConversationId)
	if len(list) != 1 {
		t.Fatalf("期望一轮问答，实际 %d 轮", len(list))
	}
	if list[0].Question != "帮我找演出" || list[0].Answer != "我先查。终答。" {
		t.Fatalf("问答对与终答不一致: %+v", list[0])
	}
}

// TestLifecycleClaimBusy 覆盖有效租约抢占返回 6001 与过期租约可正常抢占
func TestLifecycleClaimBusy(t *testing.T) {
	t.Run("有效租约抢占返回6001且不推帧不建轮次", func(t *testing.T) {
		runner := &lifecycleScriptedRunner{text: "不应执行"}
		fixture := newLifecycleFixtureWithRunner(t, runner)
		now := time.Now()
		fixture.conv.seed(&entity.Conversation{
			ConversationId: "conv-busy",
			UserId:         1001,
			ClaimedBy:      utils.Pointer("other"),
			ClaimedAt:      utils.Pointer(now),
			ClaimExpireAt:  utils.Pointer(now.Add(time.Minute)),
		})

		err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "查询演出")
		if !errors.Is(err, errorx.ErrConversationBusy) {
			t.Fatalf("期望返回 6001，实际 %v", err)
		}
		if frames := fixture.frames.events(); len(frames) != 0 {
			t.Fatalf("抢占失败不应推帧，实际 %v", fixture.frames.names())
		}
		if fixture.conv.deleteCallsSnapshot() != 0 {
			t.Fatalf("抢占失败不应释放他人执行权，实际调用 %d 次", fixture.conv.deleteCallsSnapshot())
		}
		if fixture.runs.upsertCount() != 0 {
			t.Fatalf("抢占失败不应建轮次，实际写入 %d 次", fixture.runs.upsertCount())
		}
		if runner.callCount() != 0 {
			t.Fatalf("抢占失败不应调用生成端口，实际调用 %d 次", runner.callCount())
		}
	})

	t.Run("过期租约可抢占并正常收口", func(t *testing.T) {
		runner := &lifecycleScriptedRunner{text: "回答", steps: 1}
		fixture := newLifecycleFixtureWithRunner(t, runner)
		now := time.Now()
		fixture.conv.seed(&entity.Conversation{
			ConversationId: "conv-expired",
			UserId:         1001,
			ClaimedBy:      utils.Pointer("other"),
			ClaimedAt:      utils.Pointer(now.Add(-2 * time.Minute)),
			ClaimExpireAt:  utils.Pointer(now.Add(-time.Minute)),
		})

		if err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "查询演出"); err != nil {
			t.Fatalf("过期租约应可抢占，实际 %v", err)
		}
		run := fixture.runs.last()
		if run == nil || run.Status != enum.RunStatusFinished || run.ConversationId != "conv-expired" {
			t.Fatalf("应复用原会话并正常收口: %+v", run)
		}
		if fixture.conv.countForUser(1001) != 1 {
			t.Fatalf("应保持单会话，实际 %d 个", fixture.conv.countForUser(1001))
		}
	})
}

// TestLifecycleConcurrentFirstConversation 覆盖同会话并发首次请求只创建一个会话且一个执行权
func TestLifecycleConcurrentFirstConversation(t *testing.T) {
	runner := &lifecycleScriptedRunner{
		text:    "回答",
		steps:   1,
		block:   true,
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	fixture := newLifecycleFixtureWithRunner(t, runner)

	done := make(chan error, 1)
	go func() {
		done <- fixture.logic.Run(context.Background(), fixture.frames, 1001, "第一轮")
	}()
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("首轮未在期限内进入生成阶段")
	}

	secondFrames := &lifecycleEmitter{}
	err := fixture.logic.Run(context.Background(), secondFrames, 1001, "第二轮")
	if !errors.Is(err, errorx.ErrConversationBusy) {
		t.Fatalf("并发首次请求应因执行权被占返回 6001，实际 %v", err)
	}
	if frames := secondFrames.events(); len(frames) != 0 {
		t.Fatalf("被抢占的请求不应推帧: %v", secondFrames.names())
	}
	if got := fixture.conv.countForUser(1001); got != 1 {
		t.Fatalf("并发首次请求只允许一个会话，实际 %d 个", got)
	}

	close(runner.release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("首轮执行失败: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("首轮未在期限内完成")
	}
	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusFinished {
		t.Fatalf("首轮终态必须为 finished: %+v", run)
	}
	if list := fixture.turns.snapshot(run.ConversationId); len(list) != 1 || list[0].Answer != "回答" {
		t.Fatalf("期望仅一轮已完成问答，实际 %+v", list)
	}
}

// TestLifecycleLeaseLost 覆盖续租失权后中断生成并按读回状态收口
func TestLifecycleLeaseLost(t *testing.T) {
	runner := &lifecycleScriptedRunner{
		text:    "半截",
		steps:   1,
		block:   true,
		started: make(chan struct{}),
	}
	fixture := newLifecycleFixtureWithRunner(t, runner)
	fixture.now = time.Now
	fixture.rebuildLogic(runner, 2*time.Millisecond, 0, 72*time.Hour, 30*time.Minute)
	fixture.conv.setLeaseRows(0)

	done := make(chan error, 1)
	go func() {
		done <- fixture.logic.Run(context.Background(), fixture.frames, 1001, "你好")
	}()
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("生成未在期限内开始")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("失权收口不应返回错误，实际 %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("续租失权后应中断生成并返回")
	}

	frames := fixture.frames.events()
	last, ok := frames[len(frames)-1].(*vo.RunError)
	if !ok || last.Message != lifecycleClaimTakenMessage {
		t.Fatalf("末帧期望 RUN_ERROR(%s)，实际 %+v", lifecycleClaimTakenMessage, frames[len(frames)-1])
	}
	if got := fixture.runs.terminalCount(); got != 0 {
		t.Fatalf("失权不应写轮次终态，实际写入 %d 次", got)
	}
	if run := fixture.runs.last(); run == nil || run.Status != enum.RunStatusRunning {
		t.Fatalf("失权后数据库应仍为 running，实际 %+v", run)
	}
	if list := fixture.turns.snapshot(fixture.runs.last().ConversationId); len(list) != 1 || list[0].Answer != "" {
		t.Fatalf("失权不应补写回答，实际 %+v", list)
	}
}

// TestLifecycleRequestContextCancellation 覆盖请求上下文取消驱动断流取消收口，且收口写库上下文已与请求解耦
func TestLifecycleRequestContextCancellation(t *testing.T) {
	runner := &lifecycleScriptedRunner{
		text:    "半截",
		steps:   1,
		block:   true,
		started: make(chan struct{}),
		onRun: func(ctx context.Context) {
			session := adapter.WorkingMemorySessionFrom(ctx)
			if session == nil {
				panic("本轮未注入工作记忆会话")
			}
			session.Record([]int64{501}, &vo.WorkingMemorySpec{City: []string{"上海"}})
		},
	}
	fixture := newLifecycleFixtureWithRunner(t, runner)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- fixture.logic.Run(ctx, fixture.frames, 1001, "你好")
	}()
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("生成未在期限内开始")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("断流取消不应返回错误，实际 %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("请求取消后应中断生成并收口")
	}

	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusCancelled {
		t.Fatalf("轮次终态期望 cancelled，实际 %+v", run)
	}
	if run.FinalText == nil || *run.FinalText != "半截" || run.Steps != 1 {
		t.Fatalf("取消应收口半截文本与步数，实际 %+v", run)
	}
	if ctxErr, written := fixture.runs.terminalWriteCtxErr(); !written || ctxErr != nil {
		t.Fatalf("收口写库应使用独立上下文，实际 written=%v ctxErr=%v", written, ctxErr)
	}
	if _, saves := fixture.workingMemory.counts(); saves != 0 {
		t.Fatalf("断流取消不应提交工作记忆，实际提交 %d 次", saves)
	}
	if list := fixture.turns.snapshot(run.ConversationId); len(list) != 1 || list[0].Answer != "" {
		t.Fatalf("断流取消不应补写回答，实际 %+v", list)
	}

	frames := fixture.frames.events()
	if frames[len(frames)-1].Name() != "RUN_FINISHED" {
		t.Fatalf("取消收口末帧期望 RUN_FINISHED，实际 %+v", frames[len(frames)-1])
	}
	if got := fixture.frames.count("RUN_FINISHED") + fixture.frames.count("RUN_ERROR"); got != 1 {
		t.Fatalf("收口帧必须唯一，实际 %d 个: %v", got, fixture.frames.names())
	}
	if fixture.frames.count("RUN_ERROR") != 0 {
		t.Fatalf("取消不应误判为异常: %v", fixture.frames.names())
	}
}

// TestLifecycleWorkingMemoryCommitAndCancel 覆盖工作记忆成功收口提交、断流取消与失败降级均不提交
func TestLifecycleWorkingMemoryCommitAndCancel(t *testing.T) {
	fixedNow := time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	recordSearch := func(ctx context.Context) {
		session := adapter.WorkingMemorySessionFrom(ctx)
		if session == nil {
			panic("本轮未注入工作记忆会话")
		}
		session.Record([]int64{501}, &vo.WorkingMemorySpec{City: []string{"上海"}})
	}
	cases := []struct {
		name       string
		runner     *lifecycleScriptedRunner
		wantStatus enum.RunStatus
		wantText   string
		wantSteps  int32
		wantSaves  int
		wantFrame  string
		wantErrMsg string
	}{
		{
			name: "成功收口提交候选工作记忆",
			runner: &lifecycleScriptedRunner{
				text: "回答", steps: 1, onRun: recordSearch,
			},
			wantStatus: enum.RunStatusFinished,
			wantText:   "回答",
			wantSteps:  1,
			wantSaves:  1,
			wantFrame:  "RUN_FINISHED",
		},
		{
			name: "断流取消不写回答不提交工作记忆",
			runner: &lifecycleScriptedRunner{
				text: "半截", steps: 1, err: context.Canceled, onRun: recordSearch,
			},
			wantStatus: enum.RunStatusCancelled,
			wantText:   "半截",
			wantSteps:  1,
			wantSaves:  0,
			wantFrame:  "RUN_FINISHED",
		},
		{
			name: "生成失败降级为统一错误且不提交工作记忆",
			runner: &lifecycleScriptedRunner{
				text: "半截", steps: 1, err: errors.New("模型不可用"), onRun: recordSearch,
			},
			wantStatus: enum.RunStatusError,
			wantText:   "半截",
			wantSteps:  1,
			wantSaves:  0,
			wantFrame:  "RUN_ERROR",
			wantErrMsg: lifecycleRunFailedMessage,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fixture := newLifecycleFixtureWithRunner(t, c.runner)
			fixture.now = func() time.Time { return fixedNow }
			fixture.rebuildLogic(c.runner, time.Second, 0, 72*time.Hour, 30*time.Minute)

			if err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "你好"); err != nil {
				t.Fatalf("运行返回错误: %v", err)
			}
			run := fixture.runs.last()
			if run == nil || run.Status != c.wantStatus {
				t.Fatalf("轮次终态期望 %s，实际 %+v", c.wantStatus, run)
			}
			if run.FinalText == nil || *run.FinalText != c.wantText {
				t.Fatalf("终态文本期望 %q，实际 %+v", c.wantText, run.FinalText)
			}
			if run.Steps != c.wantSteps {
				t.Fatalf("步数期望 %d，实际 %d", c.wantSteps, run.Steps)
			}

			_, saves := fixture.workingMemory.counts()
			if saves != c.wantSaves {
				t.Fatalf("工作记忆提交次数期望 %d，实际 %d", c.wantSaves, saves)
			}
			if c.wantSaves == 1 {
				saved := fixture.workingMemory.snapshot(run.ConversationId)
				if saved == nil || !slices.Equal(saved.Spec.City, []string{"上海"}) ||
					len(saved.SearchedProgramIds) != 1 || saved.SearchedProgramIds[0] != 501 ||
					saved.UpdatedAt != utils.FormatDateTime(fixedNow) {
					t.Fatalf("提交的工作记忆不符: %+v", saved)
				}
			}

			frames := fixture.frames.events()
			if frames[len(frames)-1].Name() != c.wantFrame {
				t.Fatalf("末帧期望 %s，实际 %+v", c.wantFrame, frames[len(frames)-1])
			}
			if got := fixture.frames.count("RUN_FINISHED") + fixture.frames.count("RUN_ERROR"); got != 1 {
				t.Fatalf("收口帧必须唯一，实际 %d 个: %v", got, fixture.frames.names())
			}
			if c.wantFrame == "RUN_ERROR" {
				runErr, ok := frames[len(frames)-1].(*vo.RunError)
				if !ok || runErr.Message != c.wantErrMsg {
					t.Fatalf("RUN_ERROR 提示期望 %q，实际 %+v", c.wantErrMsg, frames[len(frames)-1])
				}
			}
			if c.wantFrame == "RUN_ERROR" && fixture.frames.count("RUN_FINISHED") != 0 {
				t.Fatalf("错误路径不应发 RUN_FINISHED: %v", fixture.frames.names())
			}

			list := fixture.turns.snapshot(run.ConversationId)
			if len(list) != 1 {
				t.Fatalf("期望一轮问答，实际 %d 轮", len(list))
			}
			if c.wantStatus == enum.RunStatusFinished {
				if list[0].Answer != c.wantText {
					t.Fatalf("成功收口应补写回答，实际 %+v", list[0])
				}
			} else if list[0].Answer != "" {
				t.Fatalf("非成功收口不应补写回答，实际 %+v", list[0])
			}
		})
	}
}

// TestLifecycleHistoryInjectionAndRetention 覆盖历史注入窗口、条数上限、未收口跳过、UTC+8 时间标注与留存清理
func TestLifecycleHistoryInjectionAndRetention(t *testing.T) {
	fixedNow := time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	capturing := &lifecycleCapturingModel{}
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       capturing,
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return "msg_history" },
	})
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}
	fixture := newLifecycleFixtureWithRunner(t, runner)
	fixture.now = func() time.Time { return fixedNow }
	fixture.rebuildLogic(runner, time.Second, 3, 72*time.Hour, 30*time.Minute)
	fixture.turns.seed(
		&entity.ConversationTurn{TurnId: "t-retention-out", ConversationId: "conv-history", UserId: 1001,
			Question: "留存外", Answer: "留存外回答", CreatedAt: fixedNow.Add(-73 * time.Hour)},
		&entity.ConversationTurn{TurnId: "t-old", ConversationId: "conv-history", UserId: 1001,
			Question: "注入窗口外", Answer: "旧回答", CreatedAt: fixedNow.Add(-40 * time.Minute)},
		&entity.ConversationTurn{TurnId: "t-1", ConversationId: "conv-history", UserId: 1001,
			Question: "问1", Answer: "答1", CreatedAt: fixedNow.Add(-20 * time.Minute)},
		&entity.ConversationTurn{TurnId: "t-2", ConversationId: "conv-history", UserId: 1001,
			Question: "问2", Answer: "答2", CreatedAt: fixedNow.Add(-15 * time.Minute)},
		&entity.ConversationTurn{TurnId: "t-unanswered", ConversationId: "conv-history", UserId: 1001,
			Question: "未收口", CreatedAt: fixedNow.Add(-10 * time.Minute)},
		&entity.ConversationTurn{TurnId: "t-4", ConversationId: "conv-history", UserId: 1001,
			Question: "问4", Answer: "答3", CreatedAt: fixedNow.Add(-5 * time.Minute)},
	)

	if err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "本轮提问"); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	messages := capturing.lastMessages()
	type roleContent struct {
		role    schema.RoleType
		content string
	}
	got := make([]roleContent, 0)
	for _, message := range messages {
		if message.Role == schema.User || message.Role == schema.Assistant {
			got = append(got, roleContent{role: message.Role, content: message.Content})
		}
	}
	want := []roleContent{
		{role: schema.User, content: "[2026-07-01 09:45:00] 问2"},
		{role: schema.Assistant, content: "答2"},
		{role: schema.User, content: "[2026-07-01 09:55:00] 问4"},
		{role: schema.Assistant, content: "答3"},
		{role: schema.User, content: "本轮提问"},
	}
	if len(got) != len(want) {
		t.Fatalf("模型历史消息条数不符: got %+v want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 条历史消息不符: got %+v want %+v", i, got[i], want[i])
		}
	}

	questions := fixture.turns.allQuestions(1001)
	for _, question := range questions {
		if question == "留存外" {
			t.Fatalf("超出留存窗口的轮次应被软清理，实际仍存在: %v", questions)
		}
	}
	foundOld := false
	for _, question := range questions {
		if question == "注入窗口外" {
			foundOld = true
		}
	}
	if !foundOld {
		t.Fatalf("注入窗口外但仍在留存窗口内的轮次应保留: %v", questions)
	}

	list, err := fixture.logic.ListMessages(context.Background(), 1001, 10)
	if err != nil {
		t.Fatalf("查询消息列表失败: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("留存窗口内应有轮次")
	}
	cutoff := fixedNow.Add(-72 * time.Hour)
	for i, turn := range list {
		if turn.CreatedAt.Before(cutoff) {
			t.Fatalf("消息列表不应返回留存窗口外轮次: %+v", turn)
		}
		if i > 0 && turn.CreatedAt.Before(list[i-1].CreatedAt) {
			t.Fatalf("消息列表必须按创建时间升序: %+v", list)
		}
		if turn.Question == "留存外" {
			t.Fatalf("消息列表不应返回已清理轮次: %+v", turn)
		}
	}
}

// TestLifecycleModelFailureDegrades 真实运行器下模型失败降级为统一 RUN_ERROR 收口
func TestLifecycleModelFailureDegrades(t *testing.T) {
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       &lifecycleFailingModel{},
		Instruction: "系统提示",
		MaxStep:     4,
		NewId:       func() string { return "msg_failing" },
	})
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}
	fixture := newLifecycleFixtureWithRunner(t, runner)

	if err := fixture.logic.Run(context.Background(), fixture.frames, 1001, "你好"); err != nil {
		t.Fatalf("生成失败不应向调用方抛错，实际 %v", err)
	}

	frames := fixture.frames.events()
	last, ok := frames[len(frames)-1].(*vo.RunError)
	if !ok || last.Message != lifecycleRunFailedMessage {
		t.Fatalf("末帧期望 RUN_ERROR(%s)，实际 %+v", lifecycleRunFailedMessage, frames[len(frames)-1])
	}
	if fixture.frames.count("RUN_FINISHED") != 0 {
		t.Fatalf("错误路径不应发 RUN_FINISHED: %v", fixture.frames.names())
	}
	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusError {
		t.Fatalf("轮次终态期望 error，实际 %+v", run)
	}
	if list := fixture.turns.snapshot(run.ConversationId); len(list) != 1 || list[0].Answer != "" {
		t.Fatalf("错误路径不应补写回答，实际 %+v", list)
	}
}
