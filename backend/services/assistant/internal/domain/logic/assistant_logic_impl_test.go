package logic

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/run"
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
	listErr          error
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

func (f *fakeTurnRepo) UpdateTurnContent(_ context.Context, updated *entity.ConversationTurn) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateCalls++
	if f.updateErr != nil {
		return f.updateErr
	}
	for _, turn := range f.turns {
		if turn.TurnId == updated.TurnId && turn.ConversationId == updated.ConversationId {
			turn.Answer = updated.Answer
			turn.ProgramCards = utils.CloneNonNil(updated.ProgramCards)
			turn.CardMarkers = utils.CloneNonNil(updated.CardMarkers)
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
	if f.listErr != nil {
		return nil, f.listErr
	}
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

func (f *fakeTurnRepo) insertCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.insertCalls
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

// fakeRunRepo 轮次仓储替身，实现 adapter.AgentRunRepository 现有三个方法，
// 可强制终态写入行数、注入终态错误与读回状态，供终态与失权收口测试使用
type fakeRunRepo struct {
	mu                   sync.Mutex
	runs                 map[string]*entity.AgentRun
	upsertCalls          int
	selectCalls          int
	selectErr            error
	selectStatusOverride enum.RunStatus
	terminalCalls        int
	terminalErr          error
	terminalRows         int64
	terminalRowsSet      bool
	terminalStoreState   enum.RunStatus
	terminalCtxErr       error
	failIfCtxDone        bool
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
	f.selectCalls++
	if f.selectErr != nil {
		return nil, f.selectErr
	}
	run, ok := f.runs[runId]
	if !ok || run.UserId != userId {
		return nil, errorx.ErrRunNotFound
	}
	clone := cloneRun(run)
	if f.selectStatusOverride != "" {
		clone.Status = f.selectStatusOverride
	}
	return clone, nil
}

func (f *fakeRunRepo) UpdateAgentRunTerminal(ctx context.Context, run *entity.AgentRun) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.terminalCalls++
	f.terminalCtxErr = ctx.Err()
	if f.failIfCtxDone && f.terminalCtxErr != nil {
		return 0, f.terminalCtxErr
	}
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

func (f *fakeRunRepo) terminalCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.terminalCalls
}

func (f *fakeRunRepo) selectCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.selectCalls
}

func (f *fakeRunRepo) lastTerminalCtxErr() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.terminalCtxErr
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
	events []vo.Event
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
	events := f.events
	runErr := f.err
	result := f.result
	onRun := f.onRun
	f.mu.Unlock()

	if onRun != nil {
		onRun(ctx)
	}
	if text != "" {
		const messageId = "msg_fake"
		_ = emit.Emit(ctx, vo.NewTextMessageStart(messageId))
		_ = emit.Emit(ctx, vo.NewTextMessageContent(messageId, text))
		_ = emit.Emit(ctx, vo.NewTextMessageEnd(messageId))
	}
	for _, ev := range events {
		_ = emit.Emit(ctx, ev)
	}
	if block {
		<-ctx.Done()
		return result, ctx.Err()
	}
	if runErr != nil {
		return result, runErr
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
	runner     *fakeRunner
	logic      *assistantLogic
	idSeq      int

	now                func() time.Time
	memory             memory.PreferenceReader
	preferences        adapter.UserPreferenceRepository
	workingMemoryStore adapter.WorkingMemoryStore
	historyTurns       int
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
		now:             func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		historyTurns:    3,
		touchInterval:   time.Minute,
		injectWindow:    30 * time.Minute,
		retentionWindow: 72 * time.Hour,
	}
	f.workingMemoryStore = f.workingMem
	f.logic = newLogicFromFixture(f)
	return f
}

// newLogicFromFixture 按夹具当前配置构造领域逻辑入口
func newLogicFromFixture(f *logicFixture) *assistantLogic {
	return NewAssistantLogic(
		f.conv,
		f.turns,
		f.run,
		f.runner,
		f.memory,
		f.preferences,
		time.Minute,
		f.touchInterval,
		f.historyTurns,
		f.retentionWindow,
		f.injectWindow,
		f.workingMemoryStore,
		"owner-1",
		f.now,
		f.nextId,
	).(*assistantLogic)
}

// rebuildLogic 按夹具当前配置重建领域逻辑入口，用于调整配置后仍走 f.logic 的场景
func (f *logicFixture) rebuildLogic() {
	f.logic = newLogicFromFixture(f)
}

func (f *logicFixture) nextId() string {
	f.idSeq++
	return fmt.Sprintf("id-%d", f.idSeq)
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
	wantNames := []string{
		"RUN_STARTED",
		"TEXT_MESSAGE_START",
		"TEXT_MESSAGE_CONTENT",
		"TEXT_MESSAGE_END",
		"RUN_FINISHED",
	}
	if got := frameNames(frames); !slices.Equal(got, wantNames) {
		t.Fatalf("帧序不符: 期望 %v，实际 %v", wantNames, got)
	}
	started, ok := frames[0].(*vo.RunStarted)
	if !ok || started.ConversationId != "id-1" || started.RunId != "id-2" {
		t.Fatalf("RUN_STARTED 内容错误: %+v", frames[0])
	}
	textStart, ok := frames[1].(*vo.TextMessageStart)
	if !ok || textStart.MessageId != "msg_fake" {
		t.Fatalf("TEXT_MESSAGE_START 消息标识错误: %+v", frames[1])
	}
	textContent, ok := frames[2].(*vo.TextMessageContent)
	if !ok || textContent.MessageId != "msg_fake" || textContent.Delta != "你好世界" {
		t.Fatalf("TEXT_MESSAGE_CONTENT 内容错误: %+v", frames[2])
	}
	textEnd, ok := frames[3].(*vo.TextMessageEnd)
	if !ok || textEnd.MessageId != "msg_fake" {
		t.Fatalf("TEXT_MESSAGE_END 消息标识错误: %+v", frames[3])
	}
	finished, ok := frames[4].(*vo.RunFinished)
	if !ok || finished.Type != vo.EventRunFinished {
		t.Fatalf("末帧期望 RUN_FINISHED，实际 %+v", frames[4])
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
	if stored.FinalText == nil || *stored.FinalText != "你好世界" || stored.Steps != 2 || stored.FinishedAt == nil {
		t.Fatalf("轮次终态字段错误: %+v", stored)
	}
	if n := f.run.terminalCount(); n != 1 {
		t.Fatalf("期望终态写入 1 次，实际 %d 次", n)
	}

	turns := f.turns.snapshot()
	if len(turns) != 1 {
		t.Fatalf("期望一轮问答，实际 %d 轮", len(turns))
	}
	if turns[0].TurnId != "id-3" || turns[0].ConversationId != "id-1" || turns[0].Question != "你好" || turns[0].Answer != "你好世界" {
		t.Fatalf("问答对错误: %+v", turns[0])
	}
	if turns[0].ProgramCards == nil || len(turns[0].ProgramCards) != 0 ||
		turns[0].CardMarkers == nil || len(turns[0].CardMarkers) != 0 {
		t.Fatalf("无检索结果轮次应落空数组，实际: cards=%v markers=%v", turns[0].ProgramCards, turns[0].CardMarkers)
	}
	if n := f.turns.updateCount(); n != 1 {
		t.Fatalf("期望补写回答 1 次，实际 %d 次", n)
	}

	if n := f.conv.deleteCount(); n != 1 {
		t.Fatalf("期望释放执行权 1 次，实际 %d 次", n)
	}
}

// TestAssistantRunTerminalRace 成功收口时 CAS 落空并读回已取消终态：不补写回答、不发成功帧
func TestAssistantRunTerminalRace(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "半截"
	f.run.terminalRowsSet = true
	f.run.terminalRows = 0
	f.run.terminalStoreState = enum.RunStatusCancelled

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}

	if n := f.run.terminalCount(); n != 1 {
		t.Fatalf("期望终态条件写入 1 次，实际 %d 次", n)
	}
	turns := f.turns.snapshot()
	if len(turns) != 1 || turns[0].Answer != "" {
		t.Fatalf("CAS 落空后不应补写回答，实际 %+v", turns)
	}
	if n := f.turns.updateCount(); n != 0 {
		t.Fatalf("CAS 落空后不应补写回答，实际调用 %d 次", n)
	}

	frames := f.emitter.snapshot()
	finished, ok := frames[len(frames)-1].(*vo.RunFinished)
	if !ok || finished.Type != vo.EventRunFinished {
		t.Fatalf("末帧期望 RUN_FINISHED，实际 %+v", frames[len(frames)-1])
	}
}

// TestAssistantRunCancelled 请求上下文取消与生成返回 context.Canceled 均收口 cancelled
func TestAssistantRunCancelled(t *testing.T) {
	newCancelFixture := func(f *logicFixture) {
		f.run.failIfCtxDone = true
		f.workingMem.data["id-1"] = &vo.WorkingMemory{
			Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
			SearchedProgramIds: []int64{101},
			UpdatedAt:          "2026-01-01 07:00:00",
		}
	}

	t.Run("请求上下文取消收口为 cancelled 且写库使用独立上下文", func(t *testing.T) {
		f := newLogicFixture()
		newCancelFixture(f)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		f.runner.block = true
		f.runner.text = "半截"
		f.runner.result = &vo.RunResult{Steps: 2}
		f.runner.onRun = func(runCtx context.Context) {
			if session := adapter.WorkingMemorySessionFrom(runCtx); session != nil {
				session.Record([]int64{201}, &vo.WorkingMemorySpec{City: []string{"上海"}})
			}
			cancel()
		}

		if err := f.logic.Run(ctx, f.emitter, 1001, "你好"); err != nil {
			t.Fatalf("取消收口不应向调用方抛错，实际 %v", err)
		}
		assertCancelledRun(t, f, "半截", 2)
	})

	t.Run("生成返回 context.Canceled 收口为 cancelled", func(t *testing.T) {
		f := newLogicFixture()
		newCancelFixture(f)
		f.runner.text = "半截"
		f.runner.result = &vo.RunResult{Steps: 3}
		f.runner.err = context.Canceled
		f.runner.onRun = func(runCtx context.Context) {
			if session := adapter.WorkingMemorySessionFrom(runCtx); session != nil {
				session.Record([]int64{201}, &vo.WorkingMemorySpec{City: []string{"上海"}})
			}
		}

		if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
			t.Fatalf("取消收口不应向调用方抛错，实际 %v", err)
		}
		assertCancelledRun(t, f, "半截", 3)
	})
}

// assertCancelledRun 断言断流取消收口的落库、收口帧与副作用约束
func assertCancelledRun(t *testing.T, f *logicFixture, wantText string, wantSteps int32) {
	t.Helper()
	if n := f.run.terminalCount(); n != 1 {
		t.Fatalf("取消期望一次写入终态，实际 %d 次", n)
	}
	if ctxErr := f.run.lastTerminalCtxErr(); ctxErr != nil {
		t.Fatalf("终态写库应使用独立上下文，实际上下文错误 %v", ctxErr)
	}
	stored := f.run.get("id-2")
	if stored == nil || stored.Status != enum.RunStatusCancelled {
		t.Fatalf("轮次终态期望 cancelled，实际 %+v", stored)
	}
	if stored.FinalText == nil || *stored.FinalText != wantText || stored.Steps != wantSteps || stored.FinishedAt == nil {
		t.Fatalf("取消终态字段错误: %+v", stored)
	}
	turns := f.turns.snapshot()
	if len(turns) != 1 || turns[0].Answer != "" {
		t.Fatalf("取消不应补写回答，实际 %+v", turns)
	}
	if n := f.turns.updateCount(); n != 0 {
		t.Fatalf("取消不应补写回答，实际调用 %d 次", n)
	}
	if _, saves := f.workingMem.counts(); saves != 0 {
		t.Fatalf("取消不应提交工作记忆，实际提交 %d 次", saves)
	}

	frames := f.emitter.snapshot()
	if len(frames) < 2 {
		t.Fatalf("取消收口帧数不足: %v", frameNames(frames))
	}
	finished, ok := frames[len(frames)-1].(*vo.RunFinished)
	if !ok || finished.Type != vo.EventRunFinished {
		t.Fatalf("末帧期望仅含 type 的 RUN_FINISHED，实际 %+v", frames[len(frames)-1])
	}
	if n := countFrames(frames, "RUN_FINISHED"); n != 1 {
		t.Fatalf("期望恰好一个 RUN_FINISHED，实际 %d 个", n)
	}
	if n := countFrames(frames, "RUN_ERROR"); n != 0 {
		t.Fatalf("取消不应发 RUN_ERROR，实际 %d 个", n)
	}
}

func TestAssistantRunFailed(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "半截"
	f.runner.result = &vo.RunResult{Steps: 3}
	f.runner.err = errors.New("模型不可用")

	if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
		t.Fatalf("生成失败不应向调用方抛错，实际 %v", err)
	}

	frames := f.emitter.snapshot()
	last, ok := frames[len(frames)-1].(*vo.RunError)
	if !ok || last.Type != vo.EventRunError || last.Message != run.RunFailedMessage {
		t.Fatalf("末帧期望 RUN_ERROR(%s)，实际 %+v", run.RunFailedMessage, frames[len(frames)-1])
	}
	if n := countFrames(frames, "RUN_FINISHED"); n != 0 {
		t.Fatalf("错误路径不应发 RUN_FINISHED，实际 %d 个", n)
	}
	turns := f.turns.snapshot()
	if len(turns) != 1 || turns[0].Answer != "" {
		t.Fatalf("错误路径不应补写回答，实际 %+v", turns)
	}
	stored := f.run.get("id-2")
	if stored == nil || stored.Status != enum.RunStatusError {
		t.Fatalf("轮次终态期望 error，实际 %+v", stored)
	}
	if stored.FinalText == nil || *stored.FinalText != "半截" || stored.Steps != 3 || stored.FinishedAt == nil {
		t.Fatalf("异常终态字段错误: %+v", stored)
	}
	if n := f.run.terminalCount(); n != 1 {
		t.Fatalf("异常终态期望写入 1 次，实际 %d 次", n)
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
	if !ok || finished.Type != vo.EventRunFinished {
		t.Fatalf("末帧期望 RUN_FINISHED，实际 %+v", frames[len(frames)-1])
	}
}

// TestAssistantRunLeaseLost 失权收口不写库，读回实际状态后按终态发帧
func TestAssistantGetRunNotFound(t *testing.T) {
	f := newLogicFixture()
	f.run.selectErr = errorx.ErrRunNotFound

	_, err := f.logic.GetRun(context.Background(), 1001, "run-x")
	if !errors.Is(err, errorx.ErrRunNotFound) {
		t.Fatalf("期望透传 6003，实际 %v", err)
	}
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
