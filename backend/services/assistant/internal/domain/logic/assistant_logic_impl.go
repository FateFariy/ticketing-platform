package logic

import (
	"context"
	"errors"
	"fmt"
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

// assistantLogic AssistantLogic 的默认实现
type assistantLogic struct {
	conversationsRepo  adapter.ConversationRepository     // 会话仓储
	turnsRepo          adapter.ConversationTurnRepository // 对话轮次仓储
	runsRepo           adapter.AgentRunRepository         // 轮次运行态仓储
	registry           *RunRegistry                       // 本进程运行登记表
	runner             adapter.AgentRunner                // 单轮生成端口
	memory             memory.PreferenceReader            // 长期记忆读取端口，nil 表示记忆关闭
	preferences        adapter.UserPreferenceRepository   // 偏好查询仓储，管理接口不依赖记忆开关
	leaseTTL           time.Duration                      // 执行权租约时长
	touchInterval      time.Duration                      // 续租间隔
	historyRounds      int                                // 注入的历史问答轮数
	retentionWindow    time.Duration                      // 历史轮次留存窗口
	injectWindow       time.Duration                      // 历史注入窗口
	workingMemoryStore adapter.WorkingMemoryStore         // 会话级工作记忆缓存，nil 表示能力关闭
	owner              string                             // 执行权持有者标识
	now                func() time.Time                   // 时钟注入
	newId              func() string                      // ID 生成器注入
	terminal           *RunTerminalWriter
}

var _ AssistantLogic = (*assistantLogic)(nil)

// NewAssistantLogic 构造领域逻辑入口；关键依赖缺失属于装配期错误
func NewAssistantLogic(conversationsRepo adapter.ConversationRepository, turnsRepo adapter.ConversationTurnRepository,
	runsRepo adapter.AgentRunRepository, registry *RunRegistry, runner adapter.AgentRunner,
	memory memory.PreferenceReader, preferences adapter.UserPreferenceRepository,
	leaseTTL time.Duration, touchInterval time.Duration, historyRounds int, retentionWindow time.Duration,
	injectWindow time.Duration, workingMemoryStore adapter.WorkingMemoryStore, owner string,
	now func() time.Time, newId func() string) AssistantLogic {
	return &assistantLogic{
		conversationsRepo:  conversationsRepo,
		turnsRepo:          turnsRepo,
		runsRepo:           runsRepo,
		registry:           registry,
		runner:             runner,
		memory:             memory,
		preferences:        preferences,
		leaseTTL:           leaseTTL,
		touchInterval:      touchInterval,
		historyRounds:      historyRounds,
		retentionWindow:    retentionWindow,
		injectWindow:       injectWindow,
		workingMemoryStore: workingMemoryStore,
		owner:              owner,
		now:                now,
		newId:              newId,
		terminal:           NewRunTerminalWriter(runsRepo, now),
	}
}

// Run 执行一轮对话：解析会话、抢占执行权、建轮次、推首帧、生成并在收口时落库与发终态帧
func (l *assistantLogic) Run(ctx context.Context, emit adapter.Emitter, userId int64, message string) error {
	conv, err := l.resolveConversation(ctx, userId)
	if err != nil {
		return err
	}
	conversationId := conv.ConversationId

	now := l.now()
	injectCutoff := now.Add(-l.injectWindow)
	if err = conv.Acquire(l.owner, now, l.leaseTTL); err != nil {
		return err
	}
	rows, err := l.conversationsRepo.UpdateConversationClaim(ctx, conv)
	if err != nil {
		return err
	}
	if rows == 0 {
		return errorx.ErrConversationBusy
	}
	defer l.releaseClaim(ctx, conversationId)

	session, err := l.loadWorkingMemorySession(ctx, conversationId)
	if err != nil {
		return err
	}

	run := entity.NewAgentRun(l.newId(), conversationId, userId)
	if err = l.runsRepo.UpsertAgentRun(ctx, run); err != nil {
		return err
	}

	l.emitFrame(ctx, emit, &vo.RunStarted{RunId: run.RunId, ConversationId: conversationId})
	l.emitFrame(ctx, emit, &vo.StateSnapshot{Status: enum.RunStatusRunning})

	genCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	genCtx = adapter.WithConversationContext(genCtx, &adapter.ConversationContext{
		ConversationId: conversationId,
		UserId:         userId,
	})
	genCtx = adapter.WithWorkingMemorySession(genCtx, session)

	sink := NewEventSink(emit, run, l.readStatus(userId, run.RunId), cancel, l.now)
	l.registry.Register(run.RunId, cancel)
	defer l.registry.Unregister(run.RunId)

	collector := &textCollector{sink: sink}
	lost := &atomic.Bool{}
	defer l.startLeaseTicker(genCtx, conversationId, cancel, lost)()

	var (
		turn   *entity.ConversationTurn
		result *vo.RunResult
		genErr error
	)
	history, err := l.loadHistory(genCtx, userId, injectCutoff)
	if err != nil {
		genErr = err
	} else if turn, genErr = l.insertTurn(genCtx, userId, conversationId, message); genErr == nil {
		input := &vo.RunInput{
			History:       history,
			MemoryBlock:   l.recallMemory(genCtx, userId),
			WorkingMemory: session.WorkingMemory(),
			Message:       message,
		}
		result, genErr = l.runner.AgentRun(genCtx, input, collector)
	}

	l.finalize(ctx, sink, run, turn, session, lost.Load(), genErr, collector.Text(), result)
	return nil
}

// loadWorkingMemorySession 加载会话工作记忆并构造本轮候选快照；存储未装配按能力关闭返回空快照，加载失败返回 ErrUnavailable
func (l *assistantLogic) loadWorkingMemorySession(ctx context.Context, conversationId string) (*adapter.WorkingMemorySession, error) {
	if l.workingMemoryStore == nil {
		return adapter.NewWorkingMemorySession(nil, adapter.DefaultWorkingMemoryMaxIds), nil
	}
	initial, err := l.workingMemoryStore.Load(ctx, conversationId)
	if err != nil {
		logx.Errorf("加载会话 %s 工作记忆失败: %v", conversationId, err)
		return nil, common.ErrUnavailable.Wrap(fmt.Errorf("加载会话 %s 工作记忆: %w", conversationId, err))
	}
	return adapter.NewWorkingMemorySession(initial, adapter.DefaultWorkingMemoryMaxIds), nil
}

// GetRun 按身份查询轮次，未命中由仓储返回 6003
func (l *assistantLogic) GetRun(ctx context.Context, userId int64, runId string) (*entity.AgentRun, error) {
	return l.runsRepo.SelectAgentRunById(ctx, userId, runId)
}

// CancelRun 条件取消轮次：胜出时触发中止，未命中运行中状态则幂等返回读回终态
func (l *assistantLogic) CancelRun(ctx context.Context, userId int64, runId string) (*entity.AgentRun, error) {
	run, err := l.runsRepo.SelectAgentRunById(ctx, userId, runId)
	if err != nil {
		return nil, err
	}
	_, won, err := l.terminal.Cancel(ctx, run)
	if err != nil {
		return nil, fmt.Errorf("取消轮次 %s: %w", runId, err)
	}
	if won {
		l.registry.Abort(ctx, runId)
		return run, nil
	}
	return l.runsRepo.SelectAgentRunById(ctx, userId, runId)
}

// ListMessages 按用户读取留存窗口内最近 limit 轮问答对后反转为升序，空结果返回空切片
func (l *assistantLogic) ListMessages(ctx context.Context, userId int64, limit int) ([]*entity.ConversationTurn, error) {
	cutoff := l.now().Add(-l.retentionWindow)
	list, err := l.turnsRepo.ListTurnByUser(ctx, userId, limit, cutoff)
	if err != nil {
		return nil, err
	}
	ascending := make([]*entity.ConversationTurn, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		ascending = append(ascending, list[i])
	}
	return ascending, nil
}

// ListPreferences 按更新时间倒序读取用户偏好；偏好仓储未装配时返回空切片
func (l *assistantLogic) ListPreferences(ctx context.Context, userId int64, limit int) ([]*entity.UserPreference, error) {
	if l.preferences == nil {
		return []*entity.UserPreference{}, nil
	}
	list, err := l.preferences.ListUserPreferenceByUser(ctx, userId, limit)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return []*entity.UserPreference{}, nil
	}
	return list, nil
}

// DeleteUserPreferences 按偏好 ID 与用户归属物理删除指定偏好，不传 ID 即清空全部；偏好仓储未装配时按 0 行幂等成功处理
func (l *assistantLogic) DeleteUserPreferences(ctx context.Context, userId int64, preferenceIds ...string) (int64, error) {
	if l.preferences == nil {
		return 0, nil
	}
	return l.preferences.DeleteUserPreferenceByIds(ctx, userId, preferenceIds...)
}

// resolveConversation 按用户身份先查后插：命中直接返回，未命中才插入并回查真实会话，并发首次请求共用同一会话身份
func (l *assistantLogic) resolveConversation(ctx context.Context, userId int64) (*entity.Conversation, error) {
	conv, err := l.conversationsRepo.SelectConversationByUser(ctx, userId)
	if err == nil {
		return conv, nil
	}
	if !errors.Is(err, errorx.ErrRunNotFound) {
		return nil, err
	}
	conv = &entity.Conversation{ConversationId: l.newId(), UserId: userId}
	if err = l.conversationsRepo.InsertConversation(ctx, conv); err != nil {
		return nil, err
	}
	return l.conversationsRepo.SelectConversationByUser(ctx, userId)
}

// releaseClaim 释放执行权，失败只记日志，避免影响本次响应
func (l *assistantLogic) releaseClaim(ctx context.Context, conversationId string) {
	if _, err := l.conversationsRepo.DeleteConversationClaim(context.WithoutCancel(ctx), conversationId, l.owner); err != nil {
		logx.Errorf("释放会话 %s 执行权失败: %v", conversationId, err)
	}
}

// readStatus 构造事件观测层所需的轮次状态读回闭包
func (l *assistantLogic) readStatus(userId int64, runId string) func(context.Context) (enum.RunStatus, error) {
	return func(ctx context.Context) (enum.RunStatus, error) {
		run, err := l.runsRepo.SelectAgentRunById(ctx, userId, runId)
		if err != nil {
			return "", err
		}
		return run.Status, nil
	}
}

// startLeaseTicker 启动续租：续租失败只记日志，失权则标记并中断生成；返回停止续租的函数
func (l *assistantLogic) startLeaseTicker(ctx context.Context, conversationId string, cancel context.CancelFunc, lost *atomic.Bool) func() {
	touchCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	go func() {
		ticker := time.NewTicker(l.touchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-touchCtx.Done():
				return
			case <-ticker.C:
				rows, err := l.conversationsRepo.UpdateConversationLease(touchCtx, conversationId, l.owner, l.now().Add(l.leaseTTL))
				if err != nil {
					logx.Errorf("续租会话 %s 执行权失败: %v", conversationId, err)
					continue
				}
				if rows == 0 {
					lost.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	return stop
}

// loadHistory 取注入窗口内最近若干轮问答对并还原为时间升序，未补写回答的轮次丢弃
func (l *assistantLogic) loadHistory(ctx context.Context, userId int64, cutoff time.Time) ([]*vo.MessagePair, error) {
	list, err := l.turnsRepo.ListTurnByUser(ctx, userId, l.historyRounds, cutoff)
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
func (l *assistantLogic) insertTurn(ctx context.Context, userId int64, conversationId, question string) (*entity.ConversationTurn, error) {
	turn := &entity.ConversationTurn{
		TurnId:         l.newId(),
		ConversationId: conversationId,
		UserId:         userId,
		Question:       question,
	}
	if err := l.turnsRepo.InsertTurn(ctx, turn); err != nil {
		return nil, err
	}
	cutoff := l.now().Add(-max(l.injectWindow, l.retentionWindow))
	if _, err := l.turnsRepo.DeleteTurnsBefore(ctx, userId, cutoff); err != nil {
		logx.Errorf("清理用户 %d 窗口外轮次失败: %v", userId, err)
	}
	return turn, nil
}

// updateTurnAnswer 成功收口补写助手回答，失败只记日志且不回改终态
func (l *assistantLogic) updateTurnAnswer(ctx context.Context, turn *entity.ConversationTurn, answer string) {
	if err := l.turnsRepo.UpdateTurnAnswer(ctx, turn.ConversationId, turn.TurnId, answer); err != nil {
		logx.Errorf("补写会话 %s 轮次 %s 助手回答失败: %v", turn.ConversationId, turn.TurnId, err)
	}
}

// finalize 收口：按失权、取消、失败、成功四条路径落库并发唯一终态帧
func (l *assistantLogic) finalize(ctx context.Context, sink *EventSink, run *entity.AgentRun, turn *entity.ConversationTurn,
	session *adapter.WorkingMemorySession, lost bool, genErr error, partial string, result *vo.RunResult) {
	if lost {
		l.finalizeLost(ctx, sink, run)
		return
	}
	if genErr != nil {
		if errors.Is(genErr, context.Canceled) {
			l.finalizeCancelled(ctx, sink, run, partial, stepsOf(result))
			return
		}
		l.finalizeFailed(ctx, sink, run, partial, stepsOf(result), genErr)
		return
	}
	l.finalizeFinished(ctx, sink, run, turn, session, partial, result)
}

// finalizeLost 失权收口：不写库，按读回状态发终态帧
func (l *assistantLogic) finalizeLost(ctx context.Context, sink *EventSink, run *entity.AgentRun) {
	writeCtx := context.WithoutCancel(ctx)
	status, err := l.terminal.ReadStatus(writeCtx, run)
	if err != nil || status == "" {
		logx.Errorf("读回轮次 %s 执行权状态失败: %v", run.RunId, err)
		emitTerminalFrame(writeCtx, sink, &vo.RunError{Code: runErrorInternalCode, Msg: claimTakenMessage})
		return
	}
	switch status {
	case enum.RunStatusFinished, enum.RunStatusCancelled:
		emitTerminalFrame(writeCtx, sink, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: status})
	default:
		emitTerminalFrame(writeCtx, sink, &vo.RunError{Code: runErrorInternalCode, Msg: claimTakenMessage})
	}
}

// finalizeCancelled 取消收口：补写半截文本与步数，不补写本轮回答
func (l *assistantLogic) finalizeCancelled(ctx context.Context, sink *EventSink, run *entity.AgentRun, partial string, steps int32) {
	writeCtx := context.WithoutCancel(ctx)
	err := l.terminal.PatchCancelled(writeCtx, run, partial, steps)
	if err != nil {
		return
	}
	emitTerminalFrame(writeCtx, sink, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: enum.RunStatusCancelled})
}

// finalizeFailed 失败收口：写异常终态；并发取消抢赢 CAS 时改发 RUN_FINISHED(cancelled)
func (l *assistantLogic) finalizeFailed(ctx context.Context, sink *EventSink, run *entity.AgentRun, partial string, steps int32, genErr error) {
	writeCtx := context.WithoutCancel(ctx)
	status, _ := l.terminal.Fail(writeCtx, run, partial, steps, genErr)
	if status == enum.RunStatusCancelled {
		emitTerminalFrame(writeCtx, sink, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: enum.RunStatusCancelled})
		return
	}
	emitTerminalFrame(writeCtx, sink, &vo.RunError{Code: runErrorInternalCode, Msg: runFailedMessage})
}

// finalizeFinished 成功收口：CAS 写终态、补写本轮回答、提交候选工作记忆并发 RUN_FINISHED；
// 并发取消抢赢时不补写回答、不提交工作记忆，改发 RUN_FINISHED(cancelled)
func (l *assistantLogic) finalizeFinished(ctx context.Context, sink *EventSink, run *entity.AgentRun, turn *entity.ConversationTurn,
	session *adapter.WorkingMemorySession, partial string, result *vo.RunResult) {
	writeCtx := context.WithoutCancel(ctx)
	steps := stepsOf(result)
	finalText := partial
	if finalText == "" && result != nil {
		finalText = result.FinalText
	}
	status, _ := l.terminal.Finish(writeCtx, run, finalText, steps)
	if status == enum.RunStatusFinished {
		l.updateTurnAnswer(writeCtx, turn, finalText)
		l.commitWorkingMemory(writeCtx, run.ConversationId, session)
	}
	emitTerminalFrame(writeCtx, sink, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: status})
}

// commitWorkingMemory 成功收口后提交候选工作记忆；不可提交、无检索或候选无变化时不写，失败只记日志
func (l *assistantLogic) commitWorkingMemory(ctx context.Context, conversationId string, session *adapter.WorkingMemorySession) {
	if session == nil || l.workingMemoryStore == nil {
		return
	}
	candidate, ok := session.CommitCandidate(utils.FormatDateTime(l.now()))
	if !ok {
		return
	}
	if err := l.workingMemoryStore.Save(ctx, conversationId, candidate); err != nil {
		logx.Errorf("提交会话 %s 工作记忆失败: %v", conversationId, err)
	}
}

// recallMemory 读取本轮记忆注入块；记忆关闭或读取失败时为空块
func (l *assistantLogic) recallMemory(ctx context.Context, userId int64) string {
	if l.memory == nil {
		return ""
	}
	return l.memory.Recall(ctx, userId)
}

// emitFrame 写非终态帧，失败只记日志，客户端断连不改变本轮终态
func (l *assistantLogic) emitFrame(ctx context.Context, emit adapter.Emitter, e vo.Event) {
	if err := emit.Emit(ctx, e); err != nil {
		logx.Errorf("发送事件 %s 失败: %v", e.Name(), err)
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
