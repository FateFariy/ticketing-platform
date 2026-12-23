package logic

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

const (
	messageRoleAssistant       = "assistant"    // AG-UI 助手文本消息角色
	runErrorInternalCode int32 = 0              // 无业务错误码的内部错误
	claimTakenMessage          = "执行权已被接管"      // 执行权被其他实例接管时的提示
	runFailedMessage           = "本轮执行失败，请稍后重试" // 生成失败时对外暴露的提示
)

// runExecutor 一轮对话的生成执行器
type runExecutor struct {
	conversationsRepo  adapter.ConversationRepository
	turnsRepo          adapter.ConversationTurnRepository
	runsRepo           adapter.AgentRunRepository
	registry           *RunRegistry
	runner             adapter.AgentRunner
	memory             memory.PreferenceReader
	terminal           *RunTerminalWriter
	workingMemoryStore adapter.WorkingMemoryStore
	leaseTTL           time.Duration
	touchInterval      time.Duration
	historyRounds      int
	retentionWindow    time.Duration
	injectWindow       time.Duration
	owner              string
	now                func() time.Time
	newId              func() string
}

// runState 一轮对话的可变状态，仅作为 Execute 的局部变量在各阶段间传递
type runState struct {
	conv         *entity.Conversation
	injectCutoff time.Time
	session      *adapter.WorkingMemorySession
	run          *entity.AgentRun
	genCtx       context.Context
	cancel       context.CancelFunc
	sink         *EventSink
	collector    *textCollector
	lost         atomic.Bool
	turn         *entity.ConversationTurn
	result       *vo.RunResult
	genErr       error
}

// Execute 按 acquire → prepare → generate → finalize 执行一轮对话，本轮状态仅存在于局部 st
func (e *runExecutor) Execute(ctx context.Context, emit adapter.Emitter, userId int64, message string) error {
	st := &runState{}
	if err := e.acquire(ctx, userId, st); err != nil {
		return err
	}
	defer e.releaseClaim(ctx, st)

	if err := e.prepare(ctx, emit, userId, st); err != nil {
		return err
	}
	defer st.cancel()
	defer e.registry.Unregister(st.run.RunId)
	defer e.startLeaseTicker(st)()

	e.generate(userId, message, st)
	e.finalize(ctx, st)
	return nil
}

// acquire 解析会话并抢占执行权，抢占成功时记录历史注入下界
func (e *runExecutor) acquire(ctx context.Context, userId int64, st *runState) error {
	conv, err := e.resolveConversation(ctx, userId)
	if err != nil {
		return err
	}
	st.conv = conv
	now := e.now()
	st.injectCutoff = now.Add(-e.injectWindow)
	if err = conv.Acquire(e.owner, now, e.leaseTTL); err != nil {
		return err
	}
	rows, err := e.conversationsRepo.UpdateConversationClaim(ctx, conv)
	if err != nil {
		return err
	}
	if rows == 0 {
		return errorx.ErrConversationBusy
	}
	return nil
}

// prepare 加载工作记忆、建轮次并推首帧、构造生成上下文与事件观测层并登记取消
func (e *runExecutor) prepare(ctx context.Context, emit adapter.Emitter, userId int64, st *runState) error {
	conversationId := st.conv.ConversationId
	session, err := e.loadWorkingMemorySession(ctx, conversationId)
	if err != nil {
		return err
	}
	st.session = session

	st.run = entity.NewAgentRun(e.newId(), conversationId, userId)
	if err = e.runsRepo.UpsertAgentRun(ctx, st.run); err != nil {
		return err
	}

	e.emitFrame(ctx, emit, &vo.RunStarted{RunId: st.run.RunId, ConversationId: conversationId})
	e.emitFrame(ctx, emit, &vo.StateSnapshot{Status: enum.RunStatusRunning})

	st.genCtx, st.cancel = context.WithCancel(context.WithoutCancel(ctx))
	st.genCtx = adapter.WithConversationContext(st.genCtx, &adapter.ConversationContext{
		ConversationId: conversationId,
		UserId:         userId,
	})
	st.genCtx = adapter.WithWorkingMemorySession(st.genCtx, session)

	st.sink = NewEventSink(emit, st.run, e.readStatus(userId, st.run.RunId), st.cancel, e.now)
	e.registry.Register(st.run.RunId, st.cancel)
	st.collector = &textCollector{sink: st.sink}
	return nil
}

// generate 载历史、落本轮提问、读取记忆并驱动单轮生成，结果或错误留待 finalize 收口
func (e *runExecutor) generate(userId int64, message string, st *runState) {
	history, err := e.loadHistory(st.genCtx, userId, st.injectCutoff)
	if err != nil {
		st.genErr = err
		return
	}
	if st.turn, st.genErr = e.insertTurn(st.genCtx, userId, st.conv.ConversationId, message); st.genErr != nil {
		return
	}
	input := &vo.RunInput{
		History:       history,
		MemoryBlock:   e.recallMemory(st.genCtx, userId),
		WorkingMemory: st.session.WorkingMemory(),
		Message:       message,
	}
	st.result, st.genErr = e.runner.AgentRun(st.genCtx, input, st.collector)
}

// finalize 收口：按失权、取消、失败、成功四条路径落库并发唯一终态帧
func (e *runExecutor) finalize(ctx context.Context, st *runState) {
	if st.lost.Load() {
		e.finalizeLost(ctx, st)
		return
	}
	if st.genErr != nil {
		if errors.Is(st.genErr, context.Canceled) {
			e.finalizeCancelled(ctx, st, st.collector.Text(), stepsOf(st.result))
			return
		}
		e.finalizeFailed(ctx, st, st.collector.Text(), stepsOf(st.result), st.genErr)
		return
	}
	e.finalizeFinished(ctx, st)
}

// finalizeLost 失权收口：不写库，按读回状态发终态帧
func (e *runExecutor) finalizeLost(ctx context.Context, st *runState) {
	writeCtx := context.WithoutCancel(ctx)
	status, err := e.terminal.ReadStatus(writeCtx, st.run)
	if err != nil || status == "" {
		logx.Errorf("读回轮次 %s 执行权状态失败: %v", st.run.RunId, err)
		emitTerminalFrame(writeCtx, st.sink, &vo.RunError{Code: runErrorInternalCode, Msg: claimTakenMessage})
		return
	}
	switch status {
	case enum.RunStatusFinished, enum.RunStatusCancelled:
		emitTerminalFrame(writeCtx, st.sink, &vo.RunFinished{RunId: st.run.RunId, ConversationId: st.run.ConversationId, Status: status})
	default:
		emitTerminalFrame(writeCtx, st.sink, &vo.RunError{Code: runErrorInternalCode, Msg: claimTakenMessage})
	}
}

// finalizeCancelled 取消收口：补写半截文本与步数，不补写本轮回答
func (e *runExecutor) finalizeCancelled(ctx context.Context, st *runState, partial string, steps int32) {
	writeCtx := context.WithoutCancel(ctx)
	if err := e.terminal.PatchCancelled(writeCtx, st.run, partial, steps); err != nil {
		return
	}
	emitTerminalFrame(writeCtx, st.sink, &vo.RunFinished{RunId: st.run.RunId, ConversationId: st.run.ConversationId, Status: enum.RunStatusCancelled})
}

// finalizeFailed 失败收口：写异常终态；并发取消抢赢 CAS 时改发 RUN_FINISHED(cancelled)
func (e *runExecutor) finalizeFailed(ctx context.Context, st *runState, partial string, steps int32, genErr error) {
	writeCtx := context.WithoutCancel(ctx)
	status, _ := e.terminal.Fail(writeCtx, st.run, partial, steps, genErr)
	if status == enum.RunStatusCancelled {
		emitTerminalFrame(writeCtx, st.sink, &vo.RunFinished{RunId: st.run.RunId, ConversationId: st.run.ConversationId, Status: enum.RunStatusCancelled})
		return
	}
	emitTerminalFrame(writeCtx, st.sink, &vo.RunError{Code: runErrorInternalCode, Msg: runFailedMessage})
}

// finalizeFinished 成功收口：CAS 写终态、补写本轮回答、提交候选工作记忆并发 RUN_FINISHED；
// 并发取消抢赢时不补写回答、不提交工作记忆，改发 RUN_FINISHED(cancelled)
func (e *runExecutor) finalizeFinished(ctx context.Context, st *runState) {
	writeCtx := context.WithoutCancel(ctx)
	partial := st.collector.Text()
	steps := stepsOf(st.result)
	finalText := partial
	if finalText == "" && st.result != nil {
		finalText = st.result.FinalText
	}
	status, _ := e.terminal.Finish(writeCtx, st.run, finalText, steps)
	if status == enum.RunStatusFinished {
		e.updateTurnAnswer(writeCtx, st.turn, finalText)
		e.commitWorkingMemory(writeCtx, st.run.ConversationId, st.session)
	}
	emitTerminalFrame(writeCtx, st.sink, &vo.RunFinished{RunId: st.run.RunId, ConversationId: st.run.ConversationId, Status: status})
}

// resolveConversation 按用户身份先查后插：命中直接返回，未命中才插入并回查真实会话，并发首次请求共用同一会话身份
func (e *runExecutor) resolveConversation(ctx context.Context, userId int64) (*entity.Conversation, error) {
	conv, err := e.conversationsRepo.SelectConversationByUser(ctx, userId)
	if err == nil {
		return conv, nil
	}
	if !errors.Is(err, errorx.ErrRunNotFound) {
		return nil, err
	}
	conv = &entity.Conversation{ConversationId: e.newId(), UserId: userId}
	if err = e.conversationsRepo.InsertConversation(ctx, conv); err != nil {
		return nil, err
	}
	return e.conversationsRepo.SelectConversationByUser(ctx, userId)
}

// releaseClaim 释放执行权，失败只记日志，避免影响本次响应
func (e *runExecutor) releaseClaim(ctx context.Context, st *runState) {
	if _, err := e.conversationsRepo.DeleteConversationClaim(context.WithoutCancel(ctx), st.conv.ConversationId, e.owner); err != nil {
		logx.Errorf("释放会话 %s 执行权失败: %v", st.conv.ConversationId, err)
	}
}

// readStatus 构造事件观测层所需的轮次状态读回闭包
func (e *runExecutor) readStatus(userId int64, runId string) func(context.Context) (enum.RunStatus, error) {
	return func(ctx context.Context) (enum.RunStatus, error) {
		run, err := e.runsRepo.SelectAgentRunById(ctx, userId, runId)
		if err != nil {
			return "", err
		}
		return run.Status, nil
	}
}

// startLeaseTicker 启动续租：续租失败只记日志，失权则标记并中断生成；返回停止续租的函数
func (e *runExecutor) startLeaseTicker(st *runState) func() {
	conversationId := st.conv.ConversationId
	touchCtx, stop := context.WithCancel(context.WithoutCancel(st.genCtx))
	go func() {
		ticker := time.NewTicker(e.touchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-touchCtx.Done():
				return
			case <-ticker.C:
				rows, err := e.conversationsRepo.UpdateConversationLease(touchCtx, conversationId, e.owner, e.now().Add(e.leaseTTL))
				if err != nil {
					logx.Errorf("续租会话 %s 执行权失败: %v", conversationId, err)
					continue
				}
				if rows == 0 {
					st.lost.Store(true)
					st.cancel()
					return
				}
			}
		}
	}()
	return stop
}

// loadWorkingMemorySession 加载会话工作记忆并构造本轮候选快照；存储未装配按能力关闭返回空快照，加载失败返回 ErrUnavailable
func (e *runExecutor) loadWorkingMemorySession(ctx context.Context, conversationId string) (*adapter.WorkingMemorySession, error) {
	if e.workingMemoryStore == nil {
		return adapter.NewWorkingMemorySession(nil, adapter.DefaultWorkingMemoryMaxIds), nil
	}
	initial, err := e.workingMemoryStore.Load(ctx, conversationId)
	if err != nil {
		logx.Errorf("加载会话 %s 工作记忆失败: %v", conversationId, err)
		return nil, common.ErrUnavailable
	}
	return adapter.NewWorkingMemorySession(initial, adapter.DefaultWorkingMemoryMaxIds), nil
}

// loadHistory 取注入窗口内最近若干轮问答对并还原为时间升序，未补写回答的轮次丢弃
func (e *runExecutor) loadHistory(ctx context.Context, userId int64, cutoff time.Time) ([]*vo.MessagePair, error) {
	list, err := e.turnsRepo.ListTurnByUser(ctx, userId, e.historyRounds, cutoff)
	if err != nil {
		return nil, err
	}
	pairs := make([]*vo.MessagePair, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		turn := list[i]
		if turn.Answer == "" {
			continue
		}
		pairs = append(pairs, &vo.MessagePair{
			User:      turn.Question,
			Assistant: turn.Answer,
			CreatedAt: utils.FormatDateTime(turn.CreatedAt),
		})
	}
	return pairs, nil
}

// insertTurn 落本轮提问并顺带按两类窗口的较大下界软删除更早轮次，回答留待成功收口补写
func (e *runExecutor) insertTurn(ctx context.Context, userId int64, conversationId, question string) (*entity.ConversationTurn, error) {
	turn := &entity.ConversationTurn{
		TurnId:         e.newId(),
		ConversationId: conversationId,
		UserId:         userId,
		Question:       question,
	}
	if err := e.turnsRepo.InsertTurn(ctx, turn); err != nil {
		return nil, err
	}
	cutoff := e.now().Add(-max(e.injectWindow, e.retentionWindow))
	if _, err := e.turnsRepo.DeleteTurnsBefore(ctx, userId, cutoff); err != nil {
		logx.Errorf("清理用户 %d 窗口外轮次失败: %v", userId, err)
	}
	return turn, nil
}

// updateTurnAnswer 成功收口补写助手回答，失败只记日志且不回改终态
func (e *runExecutor) updateTurnAnswer(ctx context.Context, turn *entity.ConversationTurn, answer string) {
	if err := e.turnsRepo.UpdateTurnAnswer(ctx, turn.ConversationId, turn.TurnId, answer); err != nil {
		logx.Errorf("补写会话 %s 轮次 %s 助手回答失败: %v", turn.ConversationId, turn.TurnId, err)
	}
}

// commitWorkingMemory 成功收口后提交候选工作记忆；不可提交、无检索或候选无变化时不写，失败只记日志
func (e *runExecutor) commitWorkingMemory(ctx context.Context, conversationId string, session *adapter.WorkingMemorySession) {
	if session == nil || e.workingMemoryStore == nil {
		return
	}
	candidate, ok := session.CommitCandidate(utils.FormatDateTime(e.now()))
	if !ok {
		return
	}
	if err := e.workingMemoryStore.Save(ctx, conversationId, candidate); err != nil {
		logx.Errorf("提交会话 %s 工作记忆失败: %v", conversationId, err)
	}
}

// recallMemory 读取本轮记忆注入块；记忆关闭或读取失败时为空块
func (e *runExecutor) recallMemory(ctx context.Context, userId int64) string {
	if e.memory == nil {
		return ""
	}
	return e.memory.Recall(ctx, userId)
}

// emitFrame 写非终态帧，失败只记日志，客户端断连不改变本轮终态
func (e *runExecutor) emitFrame(ctx context.Context, emit adapter.Emitter, ev vo.Event) {
	if err := emit.Emit(ctx, ev); err != nil {
		logx.Errorf("发送事件 %s 失败: %v", ev.Name(), err)
	}
}

// emitTerminalFrame 经事件观测层写收口帧，失败只记日志
func emitTerminalFrame(ctx context.Context, sink *EventSink, e vo.Event) {
	if err := sink.Emit(ctx, e); err != nil {
		logx.Errorf("发送收口帧 %s 失败: %v", e.Name(), err)
	}
}

// stepsOf 取运行结果步数，结果为空时记 0
func stepsOf(result *vo.RunResult) int32 {
	if result == nil {
		return 0
	}
	return result.Steps
}

// textCollector 包装事件观测层：累积文本增量并转发帧，转发失败不中断生成
type textCollector struct {
	mu   sync.Mutex
	sink adapter.Emitter
	text strings.Builder
}

var _ adapter.Emitter = (*textCollector)(nil)

// Emit 累积文本增量后转发，任何失败只记日志并返回 nil
func (c *textCollector) Emit(ctx context.Context, e vo.Event) error {
	if ev, ok := e.(*vo.TextMessageContent); ok {
		c.mu.Lock()
		c.text.WriteString(ev.Delta)
		c.mu.Unlock()
	}
	if err := c.sink.Emit(ctx, e); err != nil {
		logx.Errorf("转发事件 %s 失败: %v", e.Name(), err)
	}
	return nil
}

// Text 返回已累积的回答文本
func (c *textCollector) Text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}
