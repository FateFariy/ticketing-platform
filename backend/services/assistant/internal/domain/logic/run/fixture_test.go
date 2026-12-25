package run

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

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
			turn.ExecutionTrace = utils.CloneNonNil(updated.ExecutionTrace)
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

func (f *fakeWorkingMemoryStore) Save(_ context.Context, conversationId string, wm *vo.WorkingMemory) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	if f.data == nil {
		f.data = make(map[string]*vo.WorkingMemory)
	}
	f.data[conversationId] = wm
	f.saved = wm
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

// runFixture 组装全部 fake 依赖与被测执行器
type runFixture struct {
	conv       *fakeConversationRepo
	turns      *fakeTurnRepo
	run        *fakeRunRepo
	workingMem *fakeWorkingMemoryStore
	emitter    *frameRecorder
	runner     *fakeRunner
	idSeq      int

	now                func() time.Time
	memory             memory.PreferenceReader
	workingMemoryStore adapter.WorkingMemoryStore
	historyTurns       int
	touchInterval      time.Duration
	injectWindow       time.Duration
	retentionWindow    time.Duration
}

// newRunFixture 构造测试夹具，时钟固定以便断言租约判断
func newRunFixture() *runFixture {
	f := &runFixture{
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
	return f
}

// newExecutor 按夹具当前配置构造执行器
func (f *runFixture) newExecutor() *Executor {
	return NewRunExecutor(f.conv, f.turns, f.run, f.runner, f.memory,
		f.workingMemoryStore, time.Minute, f.touchInterval, f.historyTurns,
		f.retentionWindow, f.injectWindow, "owner-1", f.now, f.nextId)
}

// listMessages 复刻领域入口的留存窗口查询口径，供窗口过滤测试断言
func (f *runFixture) listMessages(ctx context.Context, userId int64, limit int) ([]*entity.ConversationTurn, error) {
	cutoff := f.now().Add(-f.retentionWindow)
	list, err := f.turns.ListTurnByUser(ctx, userId, limit, cutoff)
	if err != nil {
		return nil, err
	}
	ascending := make([]*entity.ConversationTurn, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		ascending = append(ascending, list[i])
	}
	return ascending, nil
}

func (f *runFixture) nextId() string {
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
