package logic

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// fakeConversationRepo 会话仓储替身，可强制抢占与续租的受影响行数
type fakeConversationRepo struct {
	mu                   sync.Mutex
	conversations        map[string]*entity.Conversation
	claimRows            int64
	claimRowsSet         bool
	leaseRows            int64
	leaseRowsSet         bool
	claimCalls           int
	leaseCalls           int
	deleteCalls          int
	insertCalls          int
	selectByUserCalls    int
	insertErr            error
	selectErr            error
	selectErrAfterInsert error
}

var _ adapter.ConversationRepository = (*fakeConversationRepo)(nil)

func newFakeConversationRepo() *fakeConversationRepo {
	return &fakeConversationRepo{conversations: make(map[string]*entity.Conversation)}
}

func cloneConversation(c *entity.Conversation) *entity.Conversation {
	clone := *c
	return &clone
}

func (f *fakeConversationRepo) SelectConversationByUser(_ context.Context, userId int64) (*entity.Conversation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.selectByUserCalls++
	if f.selectErr != nil {
		return nil, f.selectErr
	}
	if f.selectErrAfterInsert != nil && f.insertCalls > 0 {
		return nil, f.selectErrAfterInsert
	}
	for _, conv := range f.conversations {
		if conv.UserId == userId {
			return cloneConversation(conv), nil
		}
	}
	return nil, errorx.ErrRunNotFound
}

func (f *fakeConversationRepo) InsertConversation(_ context.Context, s *entity.Conversation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.insertCalls++
	if f.insertErr != nil {
		return f.insertErr
	}
	for _, conv := range f.conversations {
		if conv.UserId == s.UserId {
			return nil
		}
	}
	f.conversations[s.ConversationId] = cloneConversation(s)
	return nil
}

func (f *fakeConversationRepo) UpdateConversationClaim(_ context.Context, s *entity.Conversation) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claimCalls++
	if f.claimRowsSet {
		return f.claimRows, nil
	}
	f.conversations[s.ConversationId] = cloneConversation(s)
	return 1, nil
}

func (f *fakeConversationRepo) UpdateConversationLease(_ context.Context, conversationId, owner string, leaseExpireAt time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.leaseCalls++
	if f.leaseRowsSet {
		return f.leaseRows, nil
	}
	if conv, ok := f.conversations[conversationId]; ok {
		conv.ClaimExpireAt = utils.Pointer(leaseExpireAt)
	}
	return 1, nil
}

func (f *fakeConversationRepo) DeleteConversationClaim(_ context.Context, conversationId, owner string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCalls++
	if conv, ok := f.conversations[conversationId]; ok {
		conv.ClaimedBy = nil
		conv.ClaimedAt = nil
		conv.ClaimExpireAt = nil
	}
	return 1, nil
}

func (f *fakeConversationRepo) deleteCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleteCalls
}

// fakeTurnRepo 会话轮次仓储替身，按创建时间倒序返回并按用户与时间下界过滤
type fakeTurnRepo struct {
	mu               sync.Mutex
	turns            []*entity.ConversationTurn
	insertErrAt      int
	insertCalls      int
	updateCalls      int
	updateErr        error
	listLimits       []int
	listSinces       []time.Time
	deleteBeforeCall int
	deleteBefores    []time.Time
	deleteErr        error
}

var _ adapter.ConversationTurnRepository = (*fakeTurnRepo)(nil)

func newFakeTurnRepo() *fakeTurnRepo {
	return &fakeTurnRepo{}
}

func (f *fakeTurnRepo) InsertTurn(_ context.Context, turn *entity.ConversationTurn) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.insertCalls++
	if f.insertErrAt > 0 && f.insertCalls == f.insertErrAt {
		return errors.New("写入轮次失败")
	}
	clone := *turn
	if clone.CreatedAt.IsZero() {
		clone.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(f.insertCalls) * time.Second)
	}
	f.turns = append(f.turns, &clone)
	return nil
}

func (f *fakeTurnRepo) UpdateTurnAnswer(_ context.Context, conversationId, turnId, answer string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateCalls++
	if f.updateErr != nil {
		return f.updateErr
	}
	for _, turn := range f.turns {
		if turn.TurnId == turnId && turn.ConversationId == conversationId {
			turn.Answer = answer
			return nil
		}
	}
	return nil
}

func (f *fakeTurnRepo) ListTurnByUser(_ context.Context, userId int64, limit int, since time.Time) ([]*entity.ConversationTurn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listLimits = append(f.listLimits, limit)
	f.listSinces = append(f.listSinces, since)
	if limit <= 0 {
		return []*entity.ConversationTurn{}, nil
	}
	matched := make([]*entity.ConversationTurn, 0, len(f.turns))
	for _, turn := range f.turns {
		if turn.UserId != userId || turn.CreatedAt.Before(since) {
			continue
		}
		clone := *turn
		matched = append(matched, &clone)
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].CreatedAt.After(matched[j].CreatedAt) })
	if len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, nil
}

func (f *fakeTurnRepo) DeleteTurnsBefore(_ context.Context, userId int64, since time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteBeforeCall++
	f.deleteBefores = append(f.deleteBefores, since)
	if f.deleteErr != nil {
		return 0, f.deleteErr
	}
	kept := make([]*entity.ConversationTurn, 0, len(f.turns))
	var rows int64
	for _, turn := range f.turns {
		if turn.UserId == userId && turn.CreatedAt.Before(since) {
			rows++
			continue
		}
		kept = append(kept, turn)
	}
	f.turns = kept
	return rows, nil
}

func (f *fakeTurnRepo) snapshot() []*entity.ConversationTurn {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]*entity.ConversationTurn, 0, len(f.turns))
	for _, turn := range f.turns {
		clone := *turn
		out = append(out, &clone)
	}
	return out
}

func (f *fakeTurnRepo) updateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.updateCalls
}

func (f *fakeTurnRepo) lastListLimit() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.listLimits) == 0 {
		return 0
	}
	return f.listLimits[len(f.listLimits)-1]
}

// lastListSince 返回仓储最近一次接收到的窗口下界
func (f *fakeTurnRepo) lastListSince() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.listSinces) == 0 {
		return time.Time{}
	}
	return f.listSinces[len(f.listSinces)-1]
}

func (f *fakeTurnRepo) deleteBeforeCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleteBeforeCall
}

func (f *fakeTurnRepo) lastDeleteBefore() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.deleteBefores) == 0 {
		return time.Time{}
	}
	return f.deleteBefores[len(f.deleteBefores)-1]
}

// fakeRunRepo 轮次仓储替身，可强制终态写入行数并模拟并发取消
type fakeRunRepo struct {
	mu                 sync.Mutex
	runs               map[string]*entity.AgentRun
	upsertCalls        int
	selectErr          error
	terminalCalls      int
	terminalErr        error
	terminalRows       int64
	terminalRowsSet    bool
	terminalStoreState enum.RunStatus
	partialCalls       int
}

var _ adapter.AgentRunRepository = (*fakeRunRepo)(nil)

func newFakeRunRepo() *fakeRunRepo {
	return &fakeRunRepo{runs: make(map[string]*entity.AgentRun)}
}

func cloneRun(r *entity.AgentRun) *entity.AgentRun {
	clone := *r
	if r.FinalText != nil {
		clone.FinalText = utils.Pointer(*r.FinalText)
	}
	if r.FinishedAt != nil {
		clone.FinishedAt = utils.Pointer(*r.FinishedAt)
	}
	return &clone
}

func (f *fakeRunRepo) put(run *entity.AgentRun) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs[run.RunId] = cloneRun(run)
}

func (f *fakeRunRepo) get(runId string) *entity.AgentRun {
	f.mu.Lock()
	defer f.mu.Unlock()
	run, ok := f.runs[runId]
	if !ok {
		return nil
	}
	return cloneRun(run)
}

func (f *fakeRunRepo) UpsertAgentRun(_ context.Context, run *entity.AgentRun) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upsertCalls++
	f.runs[run.RunId] = cloneRun(run)
	return nil
}

func (f *fakeRunRepo) SelectAgentRunById(_ context.Context, userId int64, runId string) (*entity.AgentRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.selectErr != nil {
		return nil, f.selectErr
	}
	run, ok := f.runs[runId]
	if !ok || run.UserId != userId {
		return nil, errorx.ErrRunNotFound
	}
	return cloneRun(run), nil
}

func (f *fakeRunRepo) UpdateAgentRunTerminal(_ context.Context, run *entity.AgentRun) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.terminalCalls++
	if f.terminalErr != nil {
		return 0, f.terminalErr
	}
	if f.terminalRowsSet {
		if stored, ok := f.runs[run.RunId]; ok && f.terminalStoreState != "" {
			stored.Status = f.terminalStoreState
		}
		return f.terminalRows, nil
	}
	f.runs[run.RunId] = cloneRun(run)
	return 1, nil
}

func (f *fakeRunRepo) UpdateAgentRunPartial(_ context.Context, run *entity.AgentRun) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.partialCalls++
	return 1, nil
}

func (f *fakeRunRepo) terminalCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.terminalCalls
}

func (f *fakeRunRepo) partialCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.partialCalls
}

// frameRecorder 记录写出的帧，供断言帧序与帧内容
type frameRecorder struct {
	mu     sync.Mutex
	frames []vo.Event
}

var _ adapter.Emitter = (*frameRecorder)(nil)

func (r *frameRecorder) Emit(_ context.Context, e vo.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frames = append(r.frames, e)
	return nil
}

func (r *frameRecorder) snapshot() []vo.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]vo.Event(nil), r.frames...)
}

// fakeWorkingMemoryStore 工作记忆缓存替身，记录加载与提交次数并可注入错误
type fakeWorkingMemoryStore struct {
	mu      sync.Mutex
	data    map[string]*vo.WorkingMemory
	loadErr error
	saveErr error
	loads   int
	saves   int
	saved   *vo.WorkingMemory
}

var _ adapter.WorkingMemoryStore = (*fakeWorkingMemoryStore)(nil)

func (f *fakeWorkingMemoryStore) Load(_ context.Context, conversationId string) (*vo.WorkingMemory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loads++
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	return f.data[conversationId], nil
}

func (f *fakeWorkingMemoryStore) Save(_ context.Context, conversationId string, memory *vo.WorkingMemory) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	if f.data == nil {
		f.data = make(map[string]*vo.WorkingMemory)
	}
	f.data[conversationId] = memory
	f.saved = memory
	return nil
}

func (f *fakeWorkingMemoryStore) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loads, f.saves
}

// fakeRunner 生成端口替身，可回放文本、阻塞等待取消或直接返回错误
type fakeRunner struct {
	mu     sync.Mutex
	text   string
	err    error
	block  bool
	result *vo.RunResult
	input  *vo.RunInput
	onRun  func(context.Context)
	calls  int
}

var _ adapter.AgentRunner = (*fakeRunner)(nil)

func (f *fakeRunner) AgentRun(ctx context.Context, in *vo.RunInput, emit adapter.Emitter) (*vo.RunResult, error) {
	f.mu.Lock()
	f.calls++
	f.input = in
	block := f.block
	text := f.text
	runErr := f.err
	result := f.result
	onRun := f.onRun
	f.mu.Unlock()

	if onRun != nil {
		onRun(ctx)
	}
	if block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if text != "" {
		_ = emit.Emit(ctx, &vo.TextMessageStart{MessageId: "m-1", Role: messageRoleAssistant})
		_ = emit.Emit(ctx, &vo.TextMessageContent{MessageId: "m-1", Delta: text})
		_ = emit.Emit(ctx, &vo.TextMessageEnd{MessageId: "m-1"})
	}
	if runErr != nil {
		return nil, runErr
	}
	if result == nil {
		result = &vo.RunResult{}
	}
	return result, nil
}

// inputSnapshot 返回最近一次运行入参
func (f *fakeRunner) inputSnapshot() *vo.RunInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.input
}

// logicFixture 组装全部 fake 依赖与被测逻辑
type logicFixture struct {
	conv       *fakeConversationRepo
	turns      *fakeTurnRepo
	run        *fakeRunRepo
	workingMem *fakeWorkingMemoryStore
	emitter    *frameRecorder
	registry   *RunRegistry
	runner     *fakeRunner
	logic      *assistantLogic
	idSeq      int

	now                func() time.Time
	memory             memory.PreferenceReader
	workingMemoryStore adapter.WorkingMemoryStore
	touchInterval      time.Duration
	injectWindow       time.Duration
	retentionWindow    time.Duration
}

// newLogicFixture 构造测试夹具，时钟固定以便断言租约判断
func newLogicFixture() *logicFixture {
	f := &logicFixture{
		conv:            newFakeConversationRepo(),
		turns:           newFakeTurnRepo(),
		run:             newFakeRunRepo(),
		workingMem:      &fakeWorkingMemoryStore{data: make(map[string]*vo.WorkingMemory)},
		emitter:         &frameRecorder{},
		runner:          &fakeRunner{},
		registry:        NewRunRegistry(&fakeAbortSignal{}),
		now:             func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		touchInterval:   time.Minute,
		injectWindow:    30 * time.Minute,
		retentionWindow: 72 * time.Hour,
	}
	f.workingMemoryStore = f.workingMem
	f.logic = NewAssistantLogic(
		f.conv,
		f.turns,
		f.run,
		f.registry,
		f.runner,
		nil,
		nil,
		time.Minute,
		f.touchInterval,
		3,
		f.retentionWindow,
		f.injectWindow,
		f.workingMem,
		"owner-1",
		f.now,
		f.nextId,
	).(*assistantLogic)
	return f
}

// rebuildLogic 按夹具当前配置重建领域逻辑入口，用于调整配置后仍走 f.logic 的场景
func (f *logicFixture) rebuildLogic() {
	f.logic = NewAssistantLogic(
		f.conv,
		f.turns,
		f.run,
		f.registry,
		f.runner,
		f.memory,
		f.logic.preferences,
		time.Minute,
		f.touchInterval,
		3,
		f.retentionWindow,
		f.injectWindow,
		f.workingMemoryStore,
		"owner-1",
		f.now,
		f.nextId,
	).(*assistantLogic)
}

// newExecutor 按夹具当前配置构造无状态执行器，供单元级测试直接驱动辅助方法
func (f *logicFixture) newExecutor() *runExecutor {
	return &runExecutor{
		conversationsRepo:  f.conv,
		turnsRepo:          f.turns,
		runsRepo:           f.run,
		registry:           f.registry,
		runner:             f.runner,
		memory:             f.memory,
		terminal:           f.logic.terminal,
		workingMemoryStore: f.workingMemoryStore,
		leaseTTL:           time.Minute,
		touchInterval:      f.touchInterval,
		historyRounds:      3,
		retentionWindow:    f.retentionWindow,
		injectWindow:       f.injectWindow,
		owner:              "owner-1",
		now:                f.now,
		newId:              f.nextId,
	}
}

func (f *logicFixture) nextId() string {
	f.idSeq++
	return fmt.Sprintf("id-%d", f.idSeq)
}

// registryHas 判断运行是否仍登记在册
func registryHas(r *RunRegistry, runId string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.cancels[runId]
	return ok
}

func frameNames(frames []vo.Event) []string {
	names := make([]string, 0, len(frames))
	for _, e := range frames {
		names = append(names, e.Name())
	}
	return names
}

func countFrames(frames []vo.Event, name string) int {
	count := 0
	for _, e := range frames {
		if e.Name() == name {
			count++
		}
	}
	return count
}

func TestAssistantRunConversationBusy(t *testing.T) {
	f := newLogicFixture()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.conv.conversations["conv-1"] = &entity.Conversation{
		ConversationId: "conv-1",
		UserId:         1001,
		ClaimedBy:      utils.Pointer("other"),
		ClaimedAt:      utils.Pointer(now),
		ClaimExpireAt:  utils.Pointer(now.Add(time.Minute)),
	}

	err := f.logic.Run(context.Background(), f.emitter, 1001, "查询演出")

	if !errors.Is(err, errorx.ErrConversationBusy) {
		t.Fatalf("期望返回 6001，实际 %v", err)
	}
	if frames := f.emitter.snapshot(); len(frames) != 0 {
		t.Fatalf("期望零帧，实际 %v", frameNames(frames))
	}
	if n := f.conv.deleteCount(); n != 0 {
		t.Fatalf("抢占失败不应释放执行权，实际调用 %d 次", n)
	}
	if f.run.upsertCalls != 0 {
		t.Fatalf("抢占失败不应建轮次，实际写入 %d 次", f.run.upsertCalls)
	}
}

func TestAssistantRunSuccess(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "你好世界"
	f.runner.result = &vo.RunResult{Steps: 2}

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}

	frames := f.emitter.snapshot()
	if len(frames) < 4 {
		t.Fatalf("帧数不足，实际 %v", frameNames(frames))
	}
	if frames[0].Name() != "RUN_STARTED" {
		t.Fatalf("首帧期望 RUN_STARTED，实际 %s", frames[0].Name())
	}
	started, ok := frames[0].(*vo.RunStarted)
	if !ok || started.ConversationId != "id-1" {
		t.Fatalf("RUN_STARTED 内容错误: %+v", frames[0])
	}
	snapshot, ok := frames[1].(*vo.StateSnapshot)
	if frames[1].Name() != "STATE_SNAPSHOT" || !ok || snapshot.Status != enum.RunStatusRunning {
		t.Fatalf("次帧期望 running 快照，实际 %+v", frames[1])
	}

	terminal, ok := frames[len(frames)-2].(*vo.StateSnapshot)
	if !ok || terminal.Status != enum.RunStatusFinished {
		t.Fatalf("倒数第二帧期望 finished 快照，实际 %+v", frames[len(frames)-2])
	}
	finished, ok := frames[len(frames)-1].(*vo.RunFinished)
	if !ok || finished.Status != enum.RunStatusFinished {
		t.Fatalf("末帧期望 RUN_FINISHED(finished)，实际 %+v", frames[len(frames)-1])
	}
	if n := countFrames(frames, "RUN_FINISHED"); n != 1 {
		t.Fatalf("期望恰好一个 RUN_FINISHED，实际 %d 个", n)
	}
	if n := countFrames(frames, "RUN_ERROR"); n != 0 {
		t.Fatalf("成功路径不应出现 RUN_ERROR，实际 %d 个", n)
	}

	stored := f.run.get("id-2")
	if stored == nil || stored.Status != enum.RunStatusFinished {
		t.Fatalf("轮次终态错误: %+v", stored)
	}
	if stored.FinalText == nil || *stored.FinalText != "你好世界" || stored.Steps != 2 {
		t.Fatalf("轮次终态字段错误: %+v", stored)
	}

	turns := f.turns.snapshot()
	if len(turns) != 1 {
		t.Fatalf("期望一轮问答，实际 %d 轮", len(turns))
	}
	if turns[0].Question != "你好" || turns[0].Answer != "你好世界" {
		t.Fatalf("问答对错误: %+v", turns[0])
	}
	if n := f.turns.updateCount(); n != 1 {
		t.Fatalf("期望补写回答 1 次，实际 %d 次", n)
	}

	if n := f.conv.deleteCount(); n != 1 {
		t.Fatalf("期望释放执行权 1 次，实际 %d 次", n)
	}
	if registryHas(f.registry, "id-2") {
		t.Fatal("运行结束后应注销登记")
	}
}

func TestAssistantRunCancelledRace(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "半截"
	f.run.terminalRowsSet = true
	f.run.terminalRows = 0
	f.run.terminalStoreState = enum.RunStatusCancelled

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}

	if n := f.run.partialCount(); n != 1 {
		t.Fatalf("期望补写半截文本 1 次，实际 %d 次", n)
	}
	turns := f.turns.snapshot()
	if len(turns) != 1 || turns[0].Answer != "" {
		t.Fatalf("取消竞争后不应补写回答，实际 %+v", turns)
	}

	frames := f.emitter.snapshot()
	finished, ok := frames[len(frames)-1].(*vo.RunFinished)
	if !ok || finished.Status != enum.RunStatusCancelled {
		t.Fatalf("末帧期望 RUN_FINISHED(cancelled)，实际 %+v", frames[len(frames)-1])
	}
	snapshot, ok := frames[len(frames)-2].(*vo.StateSnapshot)
	if !ok || snapshot.Status != enum.RunStatusCancelled {
		t.Fatalf("倒数第二帧期望 cancelled 快照，实际 %+v", frames[len(frames)-2])
	}
}

func TestAssistantRunFailed(t *testing.T) {
	f := newLogicFixture()
	f.runner.err = errors.New("模型不可用")

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
		t.Fatalf("生成失败不应向调用方抛错，实际 %v", err)
	}

	frames := f.emitter.snapshot()
	last, ok := frames[len(frames)-1].(*vo.RunError)
	if !ok || last.Msg != runFailedMessage {
		t.Fatalf("末帧期望 RUN_ERROR，实际 %+v", frames[len(frames)-1])
	}
	if n := countFrames(frames, "RUN_FINISHED"); n != 0 {
		t.Fatalf("错误路径不应发 RUN_FINISHED，实际 %d 个", n)
	}
	turns := f.turns.snapshot()
	if len(turns) != 1 || turns[0].Answer != "" {
		t.Fatalf("错误路径不应补写回答，实际 %+v", turns)
	}
	if stored := f.run.get("id-2"); stored == nil || stored.Status != enum.RunStatusError {
		t.Fatalf("轮次终态期望 error，实际 %+v", stored)
	}
}

func TestAssistantRunAnswerUpdateFailed(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "回答"
	f.turns.updateErr = errors.New("补写回答失败")

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}

	if stored := f.run.get("id-2"); stored == nil || stored.Status != enum.RunStatusFinished {
		t.Fatalf("回答补写失败不应回改终态，实际 %+v", stored)
	}
	if n := f.turns.updateCount(); n != 1 {
		t.Fatalf("期望补写回答 1 次，实际 %d 次", n)
	}
	if turns := f.turns.snapshot(); len(turns) != 1 || turns[0].Answer != "" {
		t.Fatalf("补写失败时回答应为空，实际 %+v", turns)
	}
	frames := f.emitter.snapshot()
	finished, ok := frames[len(frames)-1].(*vo.RunFinished)
	if !ok || finished.Status != enum.RunStatusFinished {
		t.Fatalf("末帧期望 RUN_FINISHED(finished)，实际 %+v", frames[len(frames)-1])
	}
}

func TestAssistantRunLeaseLost(t *testing.T) {
	f := newLogicFixture()
	f.conv.leaseRowsSet = true
	f.conv.leaseRows = 0
	f.runner.block = true
	f.touchInterval = 2 * time.Millisecond

	done := make(chan error, 1)
	go func() { done <- f.newExecutor().Execute(context.Background(), f.emitter, 1001, "你好") }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("失权收口不应返回错误，实际 %v", err)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("续租失权后应中断生成并返回")
	}

	frames := f.emitter.snapshot()
	last, ok := frames[len(frames)-1].(*vo.RunError)
	if !ok || last.Msg != claimTakenMessage {
		t.Fatalf("末帧期望 RUN_ERROR(执行权已被接管)，实际 %+v", frames[len(frames)-1])
	}
	if n := f.run.terminalCount(); n != 0 {
		t.Fatalf("失权不应写轮次终态，实际写入 %d 次", n)
	}
	if n := f.run.partialCount(); n != 0 {
		t.Fatalf("失权不应补写半截文本，实际写入 %d 次", n)
	}
}

func TestAssistantGetRunNotFound(t *testing.T) {
	f := newLogicFixture()
	f.run.selectErr = errorx.ErrRunNotFound

	_, err := f.logic.GetRun(context.Background(), 1001, "run-x")
	if !errors.Is(err, errorx.ErrRunNotFound) {
		t.Fatalf("期望透传 6003，实际 %v", err)
	}
}

func TestAssistantCancelRun(t *testing.T) {
	t.Run("胜出返回 cancelled 并触发取消", func(t *testing.T) {
		f := newLogicFixture()
		f.run.put(entity.NewAgentRun("run-1", "conv-1", 1001))
		aborted := 0
		f.registry.Register("run-1", func() { aborted++ })

		run, err := f.logic.CancelRun(context.Background(), 1001, "run-1")
		if err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if run.Status != enum.RunStatusCancelled || run.FinishedAt == nil {
			t.Fatalf("返回实体终态错误: %+v", run)
		}
		if aborted != 1 {
			t.Fatalf("期望触发本地取消 1 次，实际 %d 次", aborted)
		}
		if n := f.run.terminalCount(); n != 1 {
			t.Fatalf("期望条件更新 1 次，实际 %d 次", n)
		}
		if stored := f.run.get("run-1"); stored == nil || stored.Status != enum.RunStatusCancelled {
			t.Fatalf("仓储终态错误: %+v", stored)
		}
	})

	t.Run("零行幂等返回读回终态", func(t *testing.T) {
		f := newLogicFixture()
		existing := entity.NewAgentRun("run-1", "conv-1", 1001)
		existing.Status = enum.RunStatusCancelled
		f.run.put(existing)
		f.run.terminalRowsSet = true
		f.run.terminalRows = 0
		aborted := 0
		f.registry.Register("run-1", func() { aborted++ })

		run, err := f.logic.CancelRun(context.Background(), 1001, "run-1")
		if err != nil {
			t.Fatalf("幂等取消失败: %v", err)
		}
		if run.Status != enum.RunStatusCancelled {
			t.Fatalf("期望返回读回终态 cancelled，实际 %s", run.Status)
		}
		if aborted != 0 {
			t.Fatalf("未胜出不应触发取消，实际 %d 次", aborted)
		}
	})
}

func TestAssistantListMessages(t *testing.T) {
	f := newLogicFixture()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := int64(1); i <= 5; i++ {
		f.turns.turns = append(f.turns.turns, &entity.ConversationTurn{
			TurnId:         fmt.Sprintf("t-%d", i),
			ConversationId: "conv-1",
			UserId:         1001,
			Question:       fmt.Sprintf("问题%d", i),
			Answer:         fmt.Sprintf("回答%d", i),
			CreatedAt:      base.Add(time.Duration(i) * time.Second),
		})
	}

	cases := []struct {
		name  string
		limit int
		want  int
	}{
		{name: "正整数截断", limit: 3, want: 3},
		{name: "超过总数", limit: 99, want: 5},
		{name: "零返回空", limit: 0, want: 0},
		{name: "负数返回空", limit: -1, want: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			list, err := f.logic.ListMessages(context.Background(), 1001, c.limit)
			if err != nil {
				t.Fatalf("查询失败: %v", err)
			}
			if n := f.turns.lastListLimit(); n != c.limit {
				t.Fatalf("仓储收到 limit = %d，期望 %d", n, c.limit)
			}
			for i := 1; i < len(list); i++ {
				if !list[i].CreatedAt.After(list[i-1].CreatedAt) {
					t.Fatalf("结果未按创建时间升序: %+v", list)
				}
			}
			if len(list) != c.want {
				t.Fatalf("期望 %d 轮，实际 %d 轮", c.want, len(list))
			}
		})
	}

	t.Run("空结果返回空切片", func(t *testing.T) {
		empty := newLogicFixture()
		list, err := empty.logic.ListMessages(context.Background(), 1001, 10)
		if err != nil {
			t.Fatalf("查询失败: %v", err)
		}
		if list == nil {
			t.Fatal("空结果应返回空切片而非 nil")
		}
		if len(list) != 0 {
			t.Fatalf("期望空结果，实际 %d 条", len(list))
		}
	})
}

func TestAssistantLoadHistorySkipsUnansweredTurn(t *testing.T) {
	f := newLogicFixture()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.turns.turns = append(f.turns.turns,
		&entity.ConversationTurn{TurnId: "t-1", ConversationId: "conv-1", UserId: 1001, Question: "问题1", Answer: "回答1", CreatedAt: base.Add(time.Second)},
		&entity.ConversationTurn{TurnId: "t-2", ConversationId: "conv-1", UserId: 1001, Question: "问题2", CreatedAt: base.Add(2 * time.Second)},
		&entity.ConversationTurn{TurnId: "t-3", ConversationId: "conv-1", UserId: 1001, Question: "问题3", Answer: "回答3", CreatedAt: base.Add(3 * time.Second)},
	)

	pairs, err := f.newExecutor().loadHistory(context.Background(), 1001, base.Add(-72*time.Hour))
	if err != nil {
		t.Fatalf("查询历史失败: %v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("未回答的轮次应被丢弃，实际 %d 组: %+v", len(pairs), pairs)
	}
	if pairs[0].User != "问题1" || pairs[0].Assistant != "回答1" || pairs[0].CreatedAt != utils.FormatDateTime(base.Add(time.Second)) {
		t.Fatalf("第一组问答错误: %+v", pairs[0])
	}
	if pairs[1].User != "问题3" || pairs[1].Assistant != "回答3" || pairs[1].CreatedAt != utils.FormatDateTime(base.Add(3*time.Second)) {
		t.Fatalf("第二组问答错误: %+v", pairs[1])
	}
	if n := f.turns.lastListLimit(); n != 3 {
		t.Fatalf("历史查询 limit 应为 3 轮，实际 %d", n)
	}
}

func TestResolveConversation(t *testing.T) {
	insertErr := errors.New("写入会话失败")
	queryErr := errors.New("查询会话失败")
	selectAfterInsertErr := errors.New("插入后回查会话失败")
	cases := []struct {
		name       string
		setup      func(*logicFixture)
		wantId     string
		wantErr    error
		wantInsert int
		wantSelect int
	}{
		{
			name:       "首次发起按 userId 创建会话",
			wantId:     "id-1",
			wantInsert: 1,
			wantSelect: 2,
		},
		{
			name: "已有会话直接返回不插入",
			setup: func(f *logicFixture) {
				f.conv.conversations["existing"] = &entity.Conversation{ConversationId: "existing", UserId: 1001}
			},
			wantId:     "existing",
			wantSelect: 1,
		},
		{
			name: "插入会话失败透传",
			setup: func(f *logicFixture) {
				f.conv.insertErr = insertErr
			},
			wantErr:    insertErr,
			wantInsert: 1,
			wantSelect: 1,
		},
		{
			name: "首次查询失败不插入",
			setup: func(f *logicFixture) {
				f.conv.selectErr = queryErr
			},
			wantErr:    queryErr,
			wantSelect: 1,
		},
		{
			name: "插入后回查失败透传",
			setup: func(f *logicFixture) {
				f.conv.selectErrAfterInsert = selectAfterInsertErr
			},
			wantErr:    selectAfterInsertErr,
			wantInsert: 1,
			wantSelect: 2,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newLogicFixture()
			if tt.setup != nil {
				tt.setup(f)
			}
			conv, err := f.newExecutor().resolveConversation(context.Background(), 1001)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("期望错误 %v，实际 %v", tt.wantErr, err)
			}
			if tt.wantErr != nil {
				if conv != nil {
					t.Fatalf("失败时不应返回会话，实际 %+v", conv)
				}
			} else if conv.ConversationId != tt.wantId || conv.UserId != 1001 {
				t.Fatalf("会话解析不符: %+v", conv)
			}
			if f.conv.insertCalls != tt.wantInsert || f.conv.selectByUserCalls != tt.wantSelect {
				t.Fatalf("期望 insert=%d、select=%d 次，实际 %d/%d", tt.wantInsert, tt.wantSelect, f.conv.insertCalls, f.conv.selectByUserCalls)
			}
		})
	}
}

func TestRetentionWindowFiltering(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	retentionCutoff := now.Add(-72 * time.Hour)
	injectCutoff := now.Add(-30 * time.Minute)
	turn := func(id string, userId int64, question, answer string, createdAt time.Time) *entity.ConversationTurn {
		return &entity.ConversationTurn{
			TurnId: id, ConversationId: "conv-1", UserId: userId,
			Question: question, Answer: answer, CreatedAt: createdAt,
		}
	}
	cases := []struct {
		name          string
		turns         []*entity.ConversationTurn
		limit         int
		wantQuestions []string
		wantPairs     []string
	}{
		{
			name: "两类窗口边界分别过滤",
			turns: []*entity.ConversationTurn{
				turn("t-ret-out", 1001, "留存外", "旧回答", retentionCutoff.Add(-time.Second)),
				turn("t-ret-edge", 1001, "留存边界", "留存回答", retentionCutoff),
				turn("t-inj-out", 1001, "注入窗口外", "中间回答", injectCutoff.Add(-time.Second)),
				turn("t-inj-edge", 1001, "注入边界", "注入回答", injectCutoff),
				turn("t-in", 1001, "窗口内", "新回答", now.Add(-time.Minute)),
			},
			limit:         10,
			wantQuestions: []string{"留存边界", "注入窗口外", "注入边界", "窗口内"},
			wantPairs:     []string{"注入边界/注入回答", "窗口内/新回答"},
		},
		{
			name: "其他用户轮次不出现",
			turns: []*entity.ConversationTurn{
				turn("t-other", 2002, "他人", "他人回答", now.Add(-time.Minute)),
				turn("t-self", 1001, "本人", "本人回答", now.Add(-10*time.Second)),
			},
			limit:         10,
			wantQuestions: []string{"本人"},
			wantPairs:     []string{"本人/本人回答"},
		},
		{
			name: "limit 截断且丢弃未收口回答",
			turns: []*entity.ConversationTurn{
				turn("t-1", 1001, "问题1", "回答1", now.Add(-3*time.Minute)),
				turn("t-2", 1001, "问题2", "", now.Add(-2*time.Minute)),
				turn("t-3", 1001, "问题3", "回答3", now.Add(-time.Minute)),
			},
			limit:         2,
			wantQuestions: []string{"问题2", "问题3"},
			wantPairs:     []string{"问题1/回答1", "问题3/回答3"},
		},
		{
			name: "非正 limit 的消息列表返回空",
			turns: []*entity.ConversationTurn{
				turn("t-1", 1001, "问题1", "回答1", now.Add(-time.Minute)),
			},
			limit:         0,
			wantQuestions: []string{},
			wantPairs:     []string{"问题1/回答1"},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newLogicFixture()
			f.turns.turns = append(f.turns.turns, tt.turns...)

			list, err := f.logic.ListMessages(context.Background(), 1001, tt.limit)
			if err != nil {
				t.Fatalf("消息列表查询失败: %v", err)
			}
			gotQuestions := make([]string, 0, len(list))
			for _, t := range list {
				gotQuestions = append(gotQuestions, t.Question)
			}
			if !slices.Equal(gotQuestions, tt.wantQuestions) {
				t.Fatalf("消息列表不符: 期望 %v，实际 %v", tt.wantQuestions, gotQuestions)
			}
			if got := f.turns.lastListSince(); !got.Equal(retentionCutoff) {
				t.Fatalf("消息列表留存下界期望 %v，实际 %v", retentionCutoff, got)
			}

			pairs, err := f.newExecutor().loadHistory(context.Background(), 1001, injectCutoff)
			if err != nil {
				t.Fatalf("历史注入查询失败: %v", err)
			}
			gotPairs := make([]string, 0, len(pairs))
			for _, p := range pairs {
				gotPairs = append(gotPairs, p.User+"/"+p.Assistant)
			}
			if !slices.Equal(gotPairs, tt.wantPairs) {
				t.Fatalf("历史注入不符: 期望 %v，实际 %v", tt.wantPairs, gotPairs)
			}
			if got := f.turns.lastListSince(); !got.Equal(injectCutoff) {
				t.Fatalf("历史注入下界期望 %v，实际 %v", injectCutoff, got)
			}
		})
	}
}

func TestInsertTurnSoftCleanup(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cleanupErr := errors.New("软清理失败")
	cases := []struct {
		name              string
		injectWindow      time.Duration
		retentionWindow   time.Duration
		deleteErr         error
		wantCleanupCutoff time.Time
		wantRemaining     []string
		wantVisible       []string
	}{
		{
			name:              "留存窗口更大时按留存窗口软清理且边界保留",
			injectWindow:      30 * time.Minute,
			retentionWindow:   72 * time.Hour,
			wantCleanupCutoff: now.Add(-72 * time.Hour),
			wantRemaining:     []string{"边界", "中间", "窗口内", "本轮"},
		},
		{
			name:              "注入窗口更大时按注入窗口软清理",
			injectWindow:      72 * time.Hour,
			retentionWindow:   30 * time.Minute,
			wantCleanupCutoff: now.Add(-72 * time.Hour),
			wantRemaining:     []string{"边界", "中间", "窗口内", "本轮"},
			wantVisible:       []string{"窗口内", "本轮"},
		},
		{
			name:              "软清理失败不中断本轮写入",
			injectWindow:      30 * time.Minute,
			retentionWindow:   72 * time.Hour,
			deleteErr:         cleanupErr,
			wantCleanupCutoff: now.Add(-72 * time.Hour),
			wantRemaining:     []string{"窗口外", "边界", "中间", "窗口内", "本轮"},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newLogicFixture()
			f.injectWindow = tt.injectWindow
			f.retentionWindow = tt.retentionWindow
			f.rebuildLogic()
			f.turns.deleteErr = tt.deleteErr
			f.turns.turns = append(f.turns.turns,
				&entity.ConversationTurn{TurnId: "t-out", UserId: 1001, Question: "窗口外", CreatedAt: now.Add(-73 * time.Hour)},
				&entity.ConversationTurn{TurnId: "t-edge", UserId: 1001, Question: "边界", Answer: "边界回答", CreatedAt: now.Add(-72 * time.Hour)},
				&entity.ConversationTurn{TurnId: "t-mid", UserId: 1001, Question: "中间", Answer: "中间回答", CreatedAt: now.Add(-time.Hour)},
				&entity.ConversationTurn{TurnId: "t-in", UserId: 1001, Question: "窗口内", Answer: "窗口内回答", CreatedAt: now.Add(-time.Minute)},
			)

			turn, err := f.newExecutor().insertTurn(context.Background(), 1001, "conv-1", "本轮")
			if err != nil {
				t.Fatalf("写入轮次失败: %v", err)
			}
			if turn.Question != "本轮" || turn.ConversationId != "conv-1" || turn.UserId != 1001 {
				t.Fatalf("本轮实体不符: %+v", turn)
			}
			if n := f.turns.deleteBeforeCalls(); n != 1 {
				t.Fatalf("期望软清理调用 1 次，实际 %d 次", n)
			}
			if got := f.turns.lastDeleteBefore(); !got.Equal(tt.wantCleanupCutoff) {
				t.Fatalf("软清理下界期望 %v，实际 %v", tt.wantCleanupCutoff, got)
			}
			got := make([]string, 0, len(f.turns.turns))
			for _, item := range f.turns.turns {
				got = append(got, item.Question)
			}
			if !slices.Equal(got, tt.wantRemaining) {
				t.Fatalf("保留轮次不符: 期望 %v，实际 %v", tt.wantRemaining, got)
			}
			if tt.wantVisible != nil {
				list, err := f.logic.ListMessages(context.Background(), 1001, 10)
				if err != nil {
					t.Fatalf("消息列表查询失败: %v", err)
				}
				visible := make([]string, 0, len(list))
				for _, item := range list {
					visible = append(visible, item.Question)
				}
				if !slices.Equal(visible, tt.wantVisible) {
					t.Fatalf("留存窗口可见轮次不符: 期望 %v，实际 %v", tt.wantVisible, visible)
				}
				pairs, err := f.newExecutor().loadHistory(context.Background(), 1001, now.Add(-f.injectWindow))
				if err != nil {
					t.Fatalf("历史注入查询失败: %v", err)
				}
				found := false
				for _, p := range pairs {
					if p.User == "中间" {
						found = true
					}
				}
				if !found {
					t.Fatalf("注入窗口内轮次仍应可注入，实际 %+v", pairs)
				}
			}
		})
	}
}

func TestAssistantRunTwoWindows(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "回答"
	now := f.now()
	injectCutoff := now.Add(-f.injectWindow)
	retentionCutoff := now.Add(-f.retentionWindow)
	cleanupCutoff := now.Add(-max(f.injectWindow, f.retentionWindow))
	f.turns.turns = append(f.turns.turns,
		&entity.ConversationTurn{TurnId: "t-old", UserId: 1001, Question: "清理外", Answer: "旧回答", CreatedAt: cleanupCutoff.Add(-time.Second)},
		&entity.ConversationTurn{TurnId: "t-middle", UserId: 1001, Question: "注入窗口外", Answer: "中间回答", CreatedAt: now.Add(-time.Hour)},
		&entity.ConversationTurn{TurnId: "t-in", UserId: 1001, Question: "窗口内", Answer: "新回答", CreatedAt: now.Add(-time.Minute)},
	)

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "本轮"); err != nil {
		t.Fatalf("运行失败: %v", err)
	}
	if n := f.turns.deleteBeforeCalls(); n != 1 {
		t.Fatalf("每轮对话应触发一次窗口外软清理，实际 %d 次", n)
	}
	if got := f.turns.lastDeleteBefore(); !got.Equal(cleanupCutoff) {
		t.Fatalf("软清理下界期望 %v，实际 %v", cleanupCutoff, got)
	}
	if len(f.turns.listSinces) != 1 || !f.turns.listSinces[0].Equal(injectCutoff) {
		t.Fatalf("历史注入应使用注入下界 %v，实际 %v", injectCutoff, f.turns.listSinces)
	}
	if _, err := f.logic.ListMessages(context.Background(), 1001, 10); err != nil {
		t.Fatalf("消息列表查询失败: %v", err)
	}
	if got := f.turns.lastListSince(); !got.Equal(retentionCutoff) {
		t.Fatalf("消息查询应使用留存下界 %v，实际 %v", retentionCutoff, got)
	}
	input := f.runner.inputSnapshot()
	if input == nil || len(input.History) != 1 || input.History[0].User != "窗口内" ||
		input.History[0].CreatedAt != utils.FormatDateTime(now.Add(-time.Minute)) {
		t.Fatalf("历史注入应只包含注入窗口内问答对并携带时间，实际 %+v", input)
	}
	got := make([]string, 0, len(f.turns.turns))
	for _, item := range f.turns.turns {
		got = append(got, item.Question)
	}
	if want := []string{"注入窗口外", "窗口内", "本轮"}; !slices.Equal(got, want) {
		t.Fatalf("软清理后保留轮次不符: 期望 %v，实际 %v", want, got)
	}
}

// TestAssistantRunWorkingMemoryCommit 表驱动验证工作记忆的成功收口提交与非提交关键分支
func TestAssistantRunWorkingMemoryCommit(t *testing.T) {
	newInitial := func() *vo.WorkingMemory {
		return &vo.WorkingMemory{
			Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
			SearchedProgramIds: []int64{101},
			UpdatedAt:          "2026-01-01 07:00:00",
		}
	}
	simulateSearch := func(ctx context.Context) {
		session := adapter.WorkingMemorySessionFrom(ctx)
		if session == nil {
			panic("本轮未注入工作记忆会话")
		}
		session.Record([]int64{201, 202}, &vo.WorkingMemorySpec{City: []string{"上海"}})
	}
	cases := []struct {
		name       string
		setup      func(*logicFixture)
		wantErr    error
		wantLoads  int
		wantSaves  int
		wantStatus enum.RunStatus
		wantSaved  *vo.WorkingMemory
	}{
		{
			name: "成功收口提交候选工作记忆",
			setup: func(f *logicFixture) {
				f.workingMem.data["id-1"] = newInitial()
				f.runner.onRun = simulateSearch
				f.runner.text = "回答"
			},
			wantLoads:  1,
			wantSaves:  1,
			wantStatus: enum.RunStatusFinished,
			wantSaved: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101, 201, 202},
				UpdatedAt:          "2026-01-01 08:00:00",
			},
		},
		{
			name: "加载失败返回错误且不建轮次不推流",
			setup: func(f *logicFixture) {
				f.workingMem.loadErr = errors.New("读取工作记忆失败")
				f.runner.onRun = simulateSearch
			},
			wantErr:   common.ErrUnavailable,
			wantLoads: 1,
			wantSaves: 0,
		},
		{
			name: "存储未装配按能力关闭正常完成一轮",
			setup: func(f *logicFixture) {
				f.workingMemoryStore = nil
				f.rebuildLogic()
				f.runner.text = "回答"
			},
			wantLoads:  0,
			wantSaves:  0,
			wantStatus: enum.RunStatusFinished,
		},
		{
			name: "取消轮次不提交",
			setup: func(f *logicFixture) {
				f.workingMem.data["id-1"] = newInitial()
				f.runner.onRun = simulateSearch
				f.runner.text = "半截"
				f.runner.err = context.Canceled
			},
			wantLoads:  1,
			wantSaves:  0,
			wantStatus: enum.RunStatusCancelled,
		},
		{
			name: "本轮无检索不提交",
			setup: func(f *logicFixture) {
				f.workingMem.data["id-1"] = newInitial()
			},
			wantLoads:  1,
			wantSaves:  0,
			wantStatus: enum.RunStatusFinished,
		},
		{
			name: "提交失败不影响终态与回答",
			setup: func(f *logicFixture) {
				f.workingMem.data["id-1"] = newInitial()
				f.workingMem.saveErr = errors.New("写入工作记忆失败")
				f.runner.onRun = simulateSearch
				f.runner.text = "回答"
			},
			wantLoads:  1,
			wantSaves:  1,
			wantStatus: enum.RunStatusFinished,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newLogicFixture()
			if c.setup != nil {
				c.setup(f)
			}
			err := f.logic.Run(context.Background(), f.emitter, 1001, "你好")
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("期望返回错误 %v，实际 %v", c.wantErr, err)
				}
				if stored := f.run.get("id-2"); stored != nil {
					t.Fatalf("加载失败不应创建轮次记录: %+v", stored)
				}
				if frames := f.emitter.snapshot(); len(frames) != 0 {
					t.Fatalf("加载失败不应推送任何帧: %+v", frames)
				}
				if turns := f.turns.snapshot(); len(turns) != 0 {
					t.Fatalf("加载失败不应落本轮轮次: %+v", turns)
				}
				if loads, saves := f.workingMem.counts(); loads != c.wantLoads || saves != 0 {
					t.Fatalf("加载失败应 load=%d、save=0，实际 load=%d、save=%d", c.wantLoads, loads, saves)
				}
				return
			}
			if err != nil {
				t.Fatalf("运行返回错误: %v", err)
			}
			loads, saves := f.workingMem.counts()
			if loads != c.wantLoads || saves != c.wantSaves {
				t.Fatalf("期望 load=%d、save=%d，实际 load=%d、save=%d", c.wantLoads, c.wantSaves, loads, saves)
			}
			if c.wantStatus == enum.RunStatusFinished {
				if stored := f.run.get("id-2"); stored == nil || stored.Status != c.wantStatus {
					t.Fatalf("轮次终态期望 %s，实际 %+v", c.wantStatus, stored)
				}
			}
			frames := f.emitter.snapshot()
			finished, ok := frames[len(frames)-1].(*vo.RunFinished)
			if !ok || finished.Status != c.wantStatus {
				t.Fatalf("末帧期望 RUN_FINISHED(%s)，实际 %+v", c.wantStatus, frames[len(frames)-1])
			}
			if c.wantSaved != nil {
				got := f.workingMem.saved
				if got == nil || !reflect.DeepEqual(*got, *c.wantSaved) {
					t.Fatalf("提交的工作记忆不符: got %+v want %+v", got, c.wantSaved)
				}
				input := f.runner.inputSnapshot()
				if input == nil || input.WorkingMemory == nil || !slices.Equal(input.WorkingMemory.Spec.City, []string{"上海"}) ||
					!slices.Equal(input.WorkingMemory.SearchedProgramIds, []int64{101}) {
					t.Fatalf("RunInput 未注入初始工作记忆快照: %+v", input)
				}
				if len(f.turns.snapshot()) != 1 || f.turns.snapshot()[0].Answer == "" {
					t.Fatalf("正常收口应补写回答: %+v", f.turns.snapshot())
				}
			}
		})
	}
}
