package logic

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// fakeConversationRepo 会话仓储替身，可强制抢占与续租的受影响行数
type fakeConversationRepo struct {
	mu            sync.Mutex
	conversations map[string]*entity.Conversation
	claimRows     int64
	claimRowsSet  bool
	leaseRows     int64
	leaseRowsSet  bool
	claimCalls    int
	leaseCalls    int
	deleteCalls   int
	upsertCalls   int
}

var _ adapter.ConversationRepository = (*fakeConversationRepo)(nil)

func newFakeConversationRepo() *fakeConversationRepo {
	return &fakeConversationRepo{conversations: make(map[string]*entity.Conversation)}
}

func cloneConversation(c *entity.Conversation) *entity.Conversation {
	clone := *c
	return &clone
}

func (f *fakeConversationRepo) SelectConversationById(_ context.Context, conversationId string) (*entity.Conversation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	conv, ok := f.conversations[conversationId]
	if !ok {
		return nil, nil
	}
	return cloneConversation(conv), nil
}

func (f *fakeConversationRepo) UpsertConversation(_ context.Context, s *entity.Conversation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upsertCalls++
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

// fakeMessageRepo 消息仓储替身，按 seq 倒序返回并按会话过滤
type fakeMessageRepo struct {
	mu          sync.Mutex
	messages    []*entity.ConversationMessage
	insertErrAt int
	insertCalls int
	listLimits  []int
}

var _ adapter.ConversationMessageRepository = (*fakeMessageRepo)(nil)

func newFakeMessageRepo() *fakeMessageRepo {
	return &fakeMessageRepo{}
}

func (f *fakeMessageRepo) SelectNextMessageSeq(_ context.Context, conversationId string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var maxSeq int64
	for _, m := range f.messages {
		if m.ConversationId == conversationId && m.Seq > maxSeq {
			maxSeq = m.Seq
		}
	}
	return maxSeq + 1, nil
}

func (f *fakeMessageRepo) InsertMessage(_ context.Context, turn *entity.ConversationMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.insertCalls++
	if f.insertErrAt > 0 && f.insertCalls == f.insertErrAt {
		return errors.New("写入消息失败")
	}
	clone := *turn
	f.messages = append(f.messages, &clone)
	return nil
}

func (f *fakeMessageRepo) ListMessageByConversation(_ context.Context, userId, conversationId string, limit int) ([]*entity.ConversationMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listLimits = append(f.listLimits, limit)
	if limit <= 0 {
		return []*entity.ConversationMessage{}, nil
	}
	matched := make([]*entity.ConversationMessage, 0, len(f.messages))
	for _, m := range f.messages {
		if m.ConversationId == conversationId {
			clone := *m
			matched = append(matched, &clone)
		}
	}
	sort.Slice(matched, func(i, j int) bool { return matched[i].Seq > matched[j].Seq })
	if len(matched) > limit {
		matched = matched[:limit]
	}
	return matched, nil
}

func (f *fakeMessageRepo) snapshot() []*entity.ConversationMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]*entity.ConversationMessage, 0, len(f.messages))
	for _, m := range f.messages {
		clone := *m
		out = append(out, &clone)
	}
	return out
}

func (f *fakeMessageRepo) lastListLimit() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.listLimits) == 0 {
		return 0
	}
	return f.listLimits[len(f.listLimits)-1]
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
	cancelledCalls     int
	cancelledRows      int64
	cancelledRowsSet   bool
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

func (f *fakeRunRepo) SelectAgentRunById(_ context.Context, userId, runId string) (*entity.AgentRun, error) {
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

func (f *fakeRunRepo) UpdateAgentRunCancelled(_ context.Context, run *entity.AgentRun) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelledCalls++
	if f.cancelledRowsSet {
		return f.cancelledRows, nil
	}
	if stored, ok := f.runs[run.RunId]; ok {
		stored.Status = enum.RunStatusCancelled
		stored.FinishedAt = run.FinishedAt
	}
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

func (f *fakeRunRepo) cancelledCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancelledCalls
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

// fakeRunner 生成端口替身，可回放文本、阻塞等待取消或直接返回错误
type fakeRunner struct {
	mu     sync.Mutex
	text   string
	err    error
	block  bool
	result *vo.RunResult
	calls  int
}

var _ adapter.AgentRunner = (*fakeRunner)(nil)

func (f *fakeRunner) AgentRun(ctx context.Context, in *vo.RunInput, emit adapter.Emitter) (*vo.RunResult, error) {
	f.mu.Lock()
	f.calls++
	block := f.block
	text := f.text
	runErr := f.err
	result := f.result
	f.mu.Unlock()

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

// logicFixture 组装全部 fake 依赖与被测逻辑
type logicFixture struct {
	conv     *fakeConversationRepo
	msg      *fakeMessageRepo
	run      *fakeRunRepo
	emitter  *frameRecorder
	registry *RunRegistry
	runner   *fakeRunner
	logic    *assistantLogic
	idSeq    int
}

// newLogicFixture 构造测试夹具，时钟固定以便断言租约判断
func newLogicFixture() *logicFixture {
	f := &logicFixture{
		conv:     newFakeConversationRepo(),
		msg:      newFakeMessageRepo(),
		run:      newFakeRunRepo(),
		emitter:  &frameRecorder{},
		runner:   &fakeRunner{},
		registry: NewRunRegistry(&fakeAbortSignal{}),
	}
	f.logic = NewAssistantLogic(&LogicDeps{
		Conversations: f.conv,
		Messages:      f.msg,
		Runs:          f.run,
		Registry:      f.registry,
		Runner:        f.runner,
		LeaseTTL:      time.Minute,
		TouchInterval: time.Minute,
		HistoryRounds: 3,
		Owner:         "owner-1",
		Now:           func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		NewId:         f.nextId,
	}).(*assistantLogic)
	return f
}

func (f *logicFixture) nextId() string {
	f.idSeq++
	return fmt.Sprintf("id-%d", f.idSeq)
}

// runContext 构造带发射口的上下文
func runContext(f *logicFixture) context.Context {
	return adapter.WithEmitter(context.Background(), f.emitter)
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
		UserId:         "user-1",
		ClaimedBy:      utils.Pointer("other"),
		ClaimedAt:      utils.Pointer(now),
		ClaimExpireAt:  utils.Pointer(now.Add(time.Minute)),
	}

	err := f.logic.Run(runContext(f), "user-1", "conv-1", "查询演出")

	if !errors.Is(err, errorx.ErrConversationBusy) {
		t.Fatalf("期望返回 7001，实际 %v", err)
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

	if err := f.logic.Run(runContext(f), "user-1", "", "你好"); err != nil {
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

	messages := f.msg.snapshot()
	if len(messages) != 2 {
		t.Fatalf("期望用户与助手各一条，实际 %d 条", len(messages))
	}
	if messages[0].Role != messageRoleUser || messages[0].Content != "你好" || messages[0].Seq != 1 {
		t.Fatalf("用户发言错误: %+v", messages[0])
	}
	if messages[1].Role != messageRoleAssistant || messages[1].Content != "你好世界" || messages[1].Seq != 2 {
		t.Fatalf("助手发言错误: %+v", messages[1])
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

	if err := f.logic.Run(runContext(f), "user-1", "", "你好"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}

	if n := f.run.partialCount(); n != 1 {
		t.Fatalf("期望补写半截文本 1 次，实际 %d 次", n)
	}
	messages := f.msg.snapshot()
	if len(messages) != 1 || messages[0].Role != messageRoleUser {
		t.Fatalf("取消竞争后不应写助手消息，实际 %+v", messages)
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

	if err := f.logic.Run(runContext(f), "user-1", "", "你好"); err != nil {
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
	if messages := f.msg.snapshot(); len(messages) != 1 {
		t.Fatalf("错误路径不应写助手消息，实际 %d 条", len(messages))
	}
	if stored := f.run.get("id-2"); stored == nil || stored.Status != enum.RunStatusError {
		t.Fatalf("轮次终态期望 error，实际 %+v", stored)
	}
}

func TestAssistantRunAssistantMessageInsertFailed(t *testing.T) {
	f := newLogicFixture()
	f.runner.text = "回答"
	f.msg.insertErrAt = 2

	if err := f.logic.Run(runContext(f), "user-1", "", "你好"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}

	if stored := f.run.get("id-2"); stored == nil || stored.Status != enum.RunStatusFinished {
		t.Fatalf("助手发言写入失败不应回改终态，实际 %+v", stored)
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
	f.logic.deps.TouchInterval = 2 * time.Millisecond

	done := make(chan error, 1)
	go func() { done <- f.logic.Run(runContext(f), "user-1", "", "你好") }()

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

	_, err := f.logic.GetRun(context.Background(), "user-1", "run-x")
	if !errors.Is(err, errorx.ErrRunNotFound) {
		t.Fatalf("期望透传 7003，实际 %v", err)
	}
}

func TestAssistantCancelRun(t *testing.T) {
	t.Run("胜出返回 cancelled 并触发取消", func(t *testing.T) {
		f := newLogicFixture()
		f.run.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
		aborted := 0
		f.registry.Register("run-1", func() { aborted++ })

		run, err := f.logic.CancelRun(context.Background(), "user-1", "run-1")
		if err != nil {
			t.Fatalf("取消失败: %v", err)
		}
		if run.Status != enum.RunStatusCancelled || run.FinishedAt == nil {
			t.Fatalf("返回实体终态错误: %+v", run)
		}
		if aborted != 1 {
			t.Fatalf("期望触发本地取消 1 次，实际 %d 次", aborted)
		}
		if n := f.run.cancelledCount(); n != 1 {
			t.Fatalf("期望条件更新 1 次，实际 %d 次", n)
		}
		if stored := f.run.get("run-1"); stored == nil || stored.Status != enum.RunStatusCancelled {
			t.Fatalf("仓储终态错误: %+v", stored)
		}
	})

	t.Run("零行幂等返回读回终态", func(t *testing.T) {
		f := newLogicFixture()
		existing := entity.NewAgentRun("run-1", "conv-1", "user-1")
		existing.Status = enum.RunStatusCancelled
		f.run.put(existing)
		f.run.cancelledRowsSet = true
		f.run.cancelledRows = 0
		aborted := 0
		f.registry.Register("run-1", func() { aborted++ })

		run, err := f.logic.CancelRun(context.Background(), "user-1", "run-1")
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
	for seq := int64(1); seq <= 5; seq++ {
		role := messageRoleUser
		if seq%2 == 0 {
			role = messageRoleAssistant
		}
		f.msg.messages = append(f.msg.messages, &entity.ConversationMessage{
			MessageId:      fmt.Sprintf("m-%d", seq),
			ConversationId: "conv-1",
			Role:           role,
			Content:        fmt.Sprintf("内容%d", seq),
			Seq:            seq,
		})
	}

	cases := []struct {
		name      string
		limit     int
		wantLimit int
	}{
		{name: "零取默认", limit: 0, wantLimit: 20},
		{name: "超上限截断", limit: 99, wantLimit: 50},
		{name: "负数取默认", limit: -1, wantLimit: 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			list, err := f.logic.ListMessages(context.Background(), "user-1", "conv-1", c.limit)
			if err != nil {
				t.Fatalf("查询失败: %v", err)
			}
			if n := f.msg.lastListLimit(); n != c.wantLimit {
				t.Fatalf("仓储收到 limit = %d，期望 %d", n, c.wantLimit)
			}
			for i := 1; i < len(list); i++ {
				if list[i-1].Seq >= list[i].Seq {
					t.Fatalf("结果未升序: %+v", list)
				}
			}
			if len(list) != 5 {
				t.Fatalf("期望 5 条消息，实际 %d 条", len(list))
			}
		})
	}

	t.Run("空结果返回空切片", func(t *testing.T) {
		empty := newLogicFixture()
		list, err := empty.logic.ListMessages(context.Background(), "user-1", "conv-1", 10)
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
