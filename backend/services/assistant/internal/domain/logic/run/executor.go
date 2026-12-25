package run

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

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
	// ClaimTakenMessage 执行权被其他实例接管时的提示
	ClaimTakenMessage = "执行权已被接管"
	// RunFailedMessage 生成失败时对外暴露的提示
	RunFailedMessage     = "本轮执行失败，请稍后重试"
	terminalWriteTimeout = 5 * time.Second // 收口写库的独立上下文超时
)

// Executor 一轮对话的生成执行器
type Executor struct {
	conversationsRepo adapter.ConversationRepository
	turnsRepo         adapter.ConversationTurnRepository
	runsRepo          adapter.AgentRunRepository
	runner            adapter.AgentRunner
	memory            memory.PreferenceReader
	workingMemory     *runWorkingMemoryManager
	leaseTTL          time.Duration
	touchInterval     time.Duration
	historyTurns      int
	retentionWindow   time.Duration
	injectWindow      time.Duration
	owner             string
	now               func() time.Time
	newId             func() string
}

// NewRunExecutor 构造单轮执行器；工作记忆管理器由 workingMemoryStore 与 now 在内部装配
func NewRunExecutor(conversationsRepo adapter.ConversationRepository, turnsRepo adapter.ConversationTurnRepository,
	runsRepo adapter.AgentRunRepository, runner adapter.AgentRunner,
	memory memory.PreferenceReader, workingMemoryStore adapter.WorkingMemoryStore,
	leaseTTL time.Duration, touchInterval time.Duration, historyTurns int, retentionWindow time.Duration,
	injectWindow time.Duration, owner string, now func() time.Time, newId func() string) *Executor {
	return &Executor{
		conversationsRepo: conversationsRepo,
		turnsRepo:         turnsRepo,
		runsRepo:          runsRepo,
		runner:            runner,
		memory:            memory,
		workingMemory:     newRunWorkingMemoryManager(workingMemoryStore, now),
		leaseTTL:          leaseTTL,
		touchInterval:     touchInterval,
		historyTurns:      historyTurns,
		retentionWindow:   retentionWindow,
		injectWindow:      injectWindow,
		owner:             owner,
		now:               now,
		newId:             newId,
	}
}

// runState 一轮对话的可变状态，仅作为 Execute 的局部变量在各阶段间传递
type runState struct {
	conv         *entity.Conversation
	injectCutoff time.Time
	session      *adapter.WorkingMemorySession
	run          *entity.AgentRun
	genCtx       context.Context
	cancel       context.CancelFunc
	collector    *textCollector
	lost         atomic.Bool
	turn         *entity.ConversationTurn
	result       *vo.RunResult
	genErr       error
}

// stepsOf 取本轮运行结果步数，结果为空时记 0
func (s *runState) stepsOf() int32 {
	if s.result == nil {
		return 0
	}
	return s.result.Steps
}

// Execute 按 acquire → prepare → generate → finalize 执行一轮对话，本轮状态仅存在于局部 st
func (e *Executor) Execute(ctx context.Context, emit adapter.Emitter, userId int64, message string) error {
	st := &runState{}
	if err := e.acquire(ctx, userId, st); err != nil {
		return err
	}
	defer e.releaseClaim(ctx, st)

	if err := e.prepare(ctx, emit, st); err != nil {
		return err
	}
	defer st.cancel()
	defer e.startLeaseTicker(st)()

	e.generate(st, message)
	e.finalize(ctx, emit, st)
	return nil
}

// acquire 解析会话并抢占执行权，抢占成功时记录历史注入下界
func (e *Executor) acquire(ctx context.Context, userId int64, st *runState) error {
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

// prepare 加载工作记忆、建轮次并推首帧、构造生成上下文与文本收集器
func (e *Executor) prepare(ctx context.Context, emit adapter.Emitter, st *runState) error {
	conversationId := st.conv.ConversationId
	userId := st.conv.UserId
	var err error
	if st.session, err = e.workingMemory.Load(ctx, conversationId); err != nil {
		return err
	}

	st.run = entity.NewAgentRun(e.newId(), conversationId, userId)
	if err = e.runsRepo.UpsertAgentRun(ctx, st.run); err != nil {
		return err
	}

	emitFrame(ctx, emit, vo.NewRunStarted(conversationId, st.run.RunId))

	// 生成上下文直接派生自请求上下文：客户端断流即取消生成并传播到模型流与工具执行
	st.genCtx, st.cancel = context.WithCancel(ctx)
	st.genCtx = adapter.WithConversationContext(st.genCtx, &adapter.ConversationContext{
		ConversationId: conversationId,
		UserId:         userId,
	})
	st.genCtx = e.workingMemory.InjectContext(st.genCtx, st.session)

	st.collector = &textCollector{sink: emit}
	return nil
}

// generate 载历史、落本轮提问、读取记忆并驱动单轮生成，结果或错误留待 finalize 收口
func (e *Executor) generate(st *runState, message string) {
	history, err := e.loadHistory(st)
	if err != nil {
		st.genErr = err
		return
	}
	if st.turn, st.genErr = e.insertTurn(st, message); st.genErr != nil {
		return
	}
	input := &vo.RunInput{
		History:            history,
		MemoryBlock:        e.recallMemory(st),
		WorkingMemoryBlock: e.workingMemory.FormatBlock(st.session),
		Message:            message,
	}
	st.result, st.genErr = e.runner.AgentRun(st.genCtx, input, st.collector)
}

// finalize 收口：按失权、断流取消、失败、成功四条路径落库，除失权按读回状态发帧外统一发唯一终态帧
func (e *Executor) finalize(ctx context.Context, emit adapter.Emitter, st *runState) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), terminalWriteTimeout)
	defer cancel()
	if st.lost.Load() {
		e.finalizeLost(writeCtx, emit, st)
		return
	}
	// 判断本轮是否因客户端断流或生成上下文取消结束，取消不归为异常
	switch {
	case errors.Is(st.genErr, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		e.finalizeCancelled(writeCtx, st)
	case st.genErr != nil:
		e.finalizeFailed(writeCtx, st)
	default:
		e.finalizeFinished(writeCtx, st)
	}
	emitTerminalByStatus(writeCtx, emit, st.run)
}

// finalizeLost 失权收口：不写库，按读回状态发终态帧
func (e *Executor) finalizeLost(ctx context.Context, emit adapter.Emitter, st *runState) {
	if err := e.readStatus(ctx, st.run); err != nil || !st.run.Status.IsTerminal() {
		logx.Errorf("读回轮次 %s 执行权状态失败: %v", st.run.RunId, err)
		emitFrame(ctx, emit, vo.NewRunError(ClaimTakenMessage))
		return
	}
	if st.run.Status == enum.RunStatusFinished || st.run.Status == enum.RunStatusCancelled {
		emitFrame(ctx, emit, vo.NewRunFinished())
		return
	}
	emitFrame(ctx, emit, vo.NewRunError(ClaimTakenMessage))
}

// finalizeCancelled 断流取消收口：一次写入 cancelled、半截文本、步数与结束时间，不写会话消息、不提交工作记忆
func (e *Executor) finalizeCancelled(ctx context.Context, st *runState) {
	e.writeTerminal(ctx, st.run, enum.RunStatusCancelled, st.collector.Text(), st.stepsOf())
}

// finalizeFailed 失败收口：写异常终态，最终状态由 finalize 统一发帧
func (e *Executor) finalizeFailed(ctx context.Context, st *runState) {
	logx.Errorf("轮次 %s 生成失败: %v", st.run.RunId, st.genErr)
	e.writeTerminal(ctx, st.run, enum.RunStatusError, st.collector.Text(), st.stepsOf())
}

// finalizeFinished 成功收口：CAS 写终态、补写本轮回答、提交候选工作记忆；并发终态抢赢时不补写回答、不提交工作记忆
func (e *Executor) finalizeFinished(ctx context.Context, st *runState) {
	partial := st.collector.Text()
	steps := st.stepsOf()
	finalText := partial
	if finalText == "" && st.result != nil {
		finalText = st.result.FinalText
	}
	e.writeTerminal(ctx, st.run, enum.RunStatusFinished, finalText, steps)
	if st.run.Status == enum.RunStatusFinished {
		e.updateTurnContent(ctx, st, finalText)
		e.workingMemory.Commit(ctx, st.run.ConversationId, st.session)
	}
}

// resolveConversation 按用户身份先查后插：命中直接返回，未命中才插入并回查真实会话，并发首次请求共用同一会话身份
func (e *Executor) resolveConversation(ctx context.Context, userId int64) (*entity.Conversation, error) {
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
func (e *Executor) releaseClaim(ctx context.Context, st *runState) {
	if _, err := e.conversationsRepo.DeleteConversationClaim(context.WithoutCancel(ctx), st.conv.ConversationId, e.owner); err != nil {
		logx.Errorf("释放会话 %s 执行权失败: %v", st.conv.ConversationId, err)
	}
}

// startLeaseTicker 启动续租：续租失败只记日志，失权则标记并中断生成；返回停止续租的函数
func (e *Executor) startLeaseTicker(st *runState) func() {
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

// loadHistory 取注入窗口内最近若干轮问答对并还原为时间升序，未补写回答的轮次丢弃
func (e *Executor) loadHistory(st *runState) ([]*vo.MessagePair, error) {
	list, err := e.turnsRepo.ListTurnByUser(st.genCtx, st.conv.UserId, e.historyTurns, st.injectCutoff)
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
func (e *Executor) insertTurn(st *runState, question string) (*entity.ConversationTurn, error) {
	userId := st.conv.UserId
	turn := &entity.ConversationTurn{
		TurnId:         e.newId(),
		ConversationId: st.conv.ConversationId,
		UserId:         userId,
		Question:       question,
	}
	if err := e.turnsRepo.InsertTurn(st.genCtx, turn); err != nil {
		return nil, err
	}
	cutoff := e.now().Add(-max(e.injectWindow, e.retentionWindow))
	if _, err := e.turnsRepo.DeleteTurnsBefore(st.genCtx, userId, cutoff); err != nil {
		logx.Errorf("清理用户 %d 窗口外轮次失败: %v", userId, err)
	}
	return turn, nil
}

// updateTurnContent 成功收口补写助手回答、节目卡快照与插入位置，失败只记日志且不回改终态
func (e *Executor) updateTurnContent(ctx context.Context, st *runState, answer string) {
	st.turn.Answer = answer
	st.turn.ProgramCards = st.collector.Cards()
	st.turn.CardMarkers = st.collector.Markers()
	if err := e.turnsRepo.UpdateTurnContent(ctx, st.turn); err != nil {
		logx.Errorf("补写会话 %s 轮次 %s 助手回答失败: %v", st.turn.ConversationId, st.turn.TurnId, err)
	}
}

// recallMemory 读取本轮记忆注入块；记忆关闭或读取失败时为空块
func (e *Executor) recallMemory(st *runState) string {
	if e.memory == nil {
		return ""
	}
	return e.memory.Recall(st.genCtx, st.conv.UserId)
}

// emitFrame 写事件帧，失败只记日志
func emitFrame(ctx context.Context, emit adapter.Emitter, ev vo.Event) {
	if err := emit.Emit(ctx, ev); err != nil {
		logx.Errorf("发送事件 %s 失败: %v", ev.Name(), err)
	}
}

// emitTerminalByStatus 按实体终态发收口帧：error 用 RUN_ERROR，其余正常完成与取消用 RUN_FINISHED
func emitTerminalByStatus(ctx context.Context, emit adapter.Emitter, run *entity.AgentRun) {
	if run.Status == enum.RunStatusError {
		emitFrame(ctx, emit, vo.NewRunError(RunFailedMessage))
		return
	}
	emitFrame(ctx, emit, vo.NewRunFinished())
}

// writeTerminal 以「仅当仍为 running」一次写入终态、最终文本、步数与结束时间，支持 finished / error / cancelled；
// 实际终态统一落在 run.Status：CAS 落空时通过 readStatus 读回数据库终态并同步实体，不覆盖已有终态
func (e *Executor) writeTerminal(ctx context.Context, run *entity.AgentRun, status enum.RunStatus, finalText string, steps int32) {
	run.FinalText = &finalText
	run.Steps = steps
	if err := run.TransitTo(status, e.now()); err != nil {
		logx.Errorf("轮次 %s 流转终态 %s 失败: %v", run.RunId, status, err)
	}
	rows, err := e.runsRepo.UpdateAgentRunTerminal(ctx, run)
	if err != nil {
		logx.Errorf("写入轮次 %s 终态失败: %v", run.RunId, err)
		return
	}
	if rows == 1 {
		return
	}
	if err = e.readStatus(ctx, run); err != nil {
		logx.Errorf("读回轮次 %s 终态失败: %v", run.RunId, err)
	}
	return
}

// readStatus 失权/竞争时读回数据库状态并同步到内存实体
func (e *Executor) readStatus(ctx context.Context, run *entity.AgentRun) error {
	read, err := e.runsRepo.SelectAgentRunById(ctx, run.UserId, run.RunId)
	if err != nil {
		return err
	}
	run.Status = read.Status
	return nil
}
