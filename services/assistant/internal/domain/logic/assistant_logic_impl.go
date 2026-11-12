package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

const (
	assistantSystemPrompt       = "你是票务平台的智能购票助手，负责理解用户的演出需求、补齐缺失条件并给出可执行的购票建议。" // 单轮生成的系统提示词
	messageRoleUser             = "user"                                         // 用户消息角色
	messageRoleAssistant        = "assistant"                                    // 助手消息角色
	defaultHistoryRounds        = 5                                              // 缺省注入的历史问答轮数
	defaultLeaseTTL             = 90 * time.Second                               // 会话执行权缺省租约时长
	defaultTouchInterval        = 30 * time.Second                               // 缺省续租间隔
	defaultListLimit            = 20                                             // 轮次列表缺省条数
	maxListLimit                = 50                                             // 轮次列表最大条数
	runErrorInternalCode  int32 = 0                                              // 无业务错误码的内部错误
	claimTakenMessage           = "执行权已被接管"                                      // 执行权被其他实例接管时的提示
	runFailedMessage            = "本轮执行失败，请稍后重试"                                 // 生成失败时对外暴露的提示
)

// LogicDeps 运行入口依赖
type LogicDeps struct {
	Conversations adapter.ConversationRepository        // 会话仓储
	Messages      adapter.ConversationMessageRepository // 对话消息仓储
	Runs          adapter.AgentRunRepository            // 轮次运行态仓储
	Registry      *RunRegistry                          // 本进程运行登记表
	Runner        adapter.AgentRunner                   // 单轮生成端口
	LeaseTTL      time.Duration                         // 执行权租约时长
	TouchInterval time.Duration                         // 续租间隔
	HistoryRounds int                                   // 注入的历史问答轮数
	Owner         string                                // 执行权持有者标识
	Now           func() time.Time                      // 时钟注入
	NewId         func() string                         // ID 生成器注入
}

// assistantLogic AssistantLogic 的默认实现
type assistantLogic struct {
	deps *LogicDeps
}

var _ AssistantLogic = (*assistantLogic)(nil)

// NewAssistantLogic 构造领域逻辑入口，依赖为空直接 panic
func NewAssistantLogic(deps *LogicDeps) AssistantLogic {
	if deps == nil || deps.Conversations == nil || deps.Messages == nil || deps.Runs == nil ||
		deps.Registry == nil || deps.Runner == nil || deps.Now == nil || deps.NewId == nil {
		panic("assistant: 领域逻辑依赖不能为空")
	}
	normalized := *deps
	if normalized.LeaseTTL <= 0 {
		normalized.LeaseTTL = defaultLeaseTTL
	}
	if normalized.TouchInterval <= 0 {
		normalized.TouchInterval = defaultTouchInterval
	}
	if normalized.HistoryRounds <= 0 {
		normalized.HistoryRounds = defaultHistoryRounds
	}
	return &assistantLogic{deps: &normalized}
}

// Run 执行一轮对话：抢占执行权、建轮次、推首帧、生成并在收口时落库与发终态帧
func (l *assistantLogic) Run(ctx context.Context, userId, conversationId, message string) error {
	emit, ok := adapter.EmitterFrom(ctx)
	if !ok || emit == nil {
		return fmt.Errorf("assistant: 上下文中缺少事件发射口")
	}

	conv, err := l.resolveConversation(ctx, userId, conversationId)
	if err != nil {
		return err
	}
	conversationId = conv.ConversationId

	now := l.deps.Now()
	if err := conv.Acquire(l.deps.Owner, now, l.deps.LeaseTTL); err != nil {
		return err
	}
	rows, err := l.deps.Conversations.UpdateConversationClaim(ctx, conv)
	if err != nil {
		return fmt.Errorf("抢占会话 %s 执行权: %w", conversationId, err)
	}
	if rows == 0 {
		return errorx.ErrConversationBusy
	}
	defer l.releaseClaim(ctx, conversationId)

	run := entity.NewAgentRun(l.deps.NewId(), conversationId, userId)
	if err := l.deps.Runs.UpsertAgentRun(ctx, run); err != nil {
		return fmt.Errorf("创建轮次: %w", err)
	}

	l.emitFrame(emit, ctx, &vo.RunStarted{RunId: run.RunId, ConversationId: conversationId})
	l.emitFrame(emit, ctx, &vo.StateSnapshot{Status: enum.RunStatusRunning})

	genCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	sink := NewEventSink(emit, run, l.readStatus(userId, run.RunId), cancel, l.deps.Now)
	l.deps.Registry.Register(run.RunId, cancel)
	defer l.deps.Registry.Unregister(run.RunId)

	collector := &textCollector{sink: sink}
	lost := &atomic.Bool{}
	defer l.startLeaseTicker(genCtx, conversationId, cancel, lost)()

	var (
		result *vo.RunResult
		genErr error
	)
	history, err := l.loadHistory(genCtx, userId, conversationId)
	if err != nil {
		genErr = err
	} else if genErr = l.appendUserMessage(genCtx, conversationId, message); genErr == nil {
		input := &vo.RunInput{
			SystemPrompt: assistantSystemPrompt,
			History:      history,
			Message:      message,
		}
		result, genErr = l.deps.Runner.AgentRun(genCtx, input, collector)
	}

	l.finalize(ctx, sink, run, lost.Load(), genErr, collector.Text(), result)
	return nil
}

// GetRun 按身份查询轮次，未命中由仓储返回 7003
func (l *assistantLogic) GetRun(ctx context.Context, userId, runId string) (*entity.AgentRun, error) {
	return l.deps.Runs.SelectAgentRunById(ctx, userId, runId)
}

// CancelRun 条件取消轮次：胜出时触发中止，未命中运行中状态则幂等返回读回终态
func (l *assistantLogic) CancelRun(ctx context.Context, userId, runId string) (*entity.AgentRun, error) {
	run, err := l.deps.Runs.SelectAgentRunById(ctx, userId, runId)
	if err != nil {
		return nil, err
	}
	run.FinishedAt = utils.Pointer(l.deps.Now())
	rows, err := l.deps.Runs.UpdateAgentRunCancelled(ctx, run)
	if err != nil {
		return nil, fmt.Errorf("取消轮次 %s: %w", runId, err)
	}
	if rows == 1 {
		l.deps.Registry.Abort(ctx, runId)
		run.Status = enum.RunStatusCancelled
		return run, nil
	}
	return l.deps.Runs.SelectAgentRunById(ctx, userId, runId)
}

// ListMessages 取最近 limit 条轮次消息后反转为升序，空结果返回空切片
func (l *assistantLogic) ListMessages(ctx context.Context, userId, conversationId string, limit int) ([]*entity.ConversationMessage, error) {
	list, err := l.deps.Messages.ListMessageByConversation(ctx, userId, conversationId, normalizeLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("查询会话 %s 消息: %w", conversationId, err)
	}
	ascending := make([]*entity.ConversationMessage, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		ascending = append(ascending, list[i])
	}
	return ascending, nil
}

// resolveConversation 解析或创建会话，非本人会话一律视为不存在
func (l *assistantLogic) resolveConversation(ctx context.Context, userId, conversationId string) (*entity.Conversation, error) {
	if conversationId == "" {
		conv := entity.NewConversation(l.deps.NewId(), userId)
		if err := l.deps.Conversations.UpsertConversation(ctx, conv); err != nil {
			return nil, fmt.Errorf("创建会话: %w", err)
		}
		return conv, nil
	}
	conv, err := l.deps.Conversations.SelectConversationById(ctx, conversationId)
	if err != nil {
		return nil, fmt.Errorf("查询会话 %s: %w", conversationId, err)
	}
	if conv == nil || conv.UserId != userId {
		return nil, errorx.ErrRunNotFound
	}
	return conv, nil
}

// releaseClaim 释放执行权，失败只记日志，避免影响本次响应
func (l *assistantLogic) releaseClaim(ctx context.Context, conversationId string) {
	if _, err := l.deps.Conversations.DeleteConversationClaim(context.WithoutCancel(ctx), conversationId, l.deps.Owner); err != nil {
		logx.Errorf("释放会话 %s 执行权失败: %v", conversationId, err)
	}
}

// readStatus 构造事件观测层所需的轮次状态读回闭包
func (l *assistantLogic) readStatus(userId, runId string) func(context.Context) (enum.RunStatus, error) {
	return func(ctx context.Context) (enum.RunStatus, error) {
		run, err := l.deps.Runs.SelectAgentRunById(ctx, userId, runId)
		if err != nil {
			return "", err
		}
		return run.Status, nil
	}
}

// startLeaseTicker 启动续租：续租失败只记日志，失权则标记并中断生成；返回停止并等待退出的函数
func (l *assistantLogic) startLeaseTicker(ctx context.Context, conversationId string, cancel context.CancelFunc, lost *atomic.Bool) func() {
	touchCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(l.deps.TouchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-touchCtx.Done():
				return
			case <-ticker.C:
				rows, err := l.deps.Conversations.UpdateConversationLease(touchCtx, conversationId, l.deps.Owner, l.deps.Now().Add(l.deps.LeaseTTL))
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
	return func() {
		stop()
		<-done
	}
}

// loadHistory 取最近若干轮消息并拼装为问答对，落单消息丢弃
func (l *assistantLogic) loadHistory(ctx context.Context, userId, conversationId string) ([]*vo.MessagePair, error) {
	list, err := l.deps.Messages.ListMessageByConversation(ctx, userId, conversationId, l.deps.HistoryRounds*2)
	if err != nil {
		return nil, fmt.Errorf("查询会话 %s 历史: %w", conversationId, err)
	}
	pairs := make([]*vo.MessagePair, 0, len(list)/2)
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Role != messageRoleUser {
			continue
		}
		if i-1 >= 0 && list[i-1].Role == messageRoleAssistant {
			pairs = append(pairs, &vo.MessagePair{User: list[i].Content, Assistant: list[i-1].Content})
			i--
		}
	}
	return pairs, nil
}

// appendUserMessage 落用户发言，序号在会话内递增
func (l *assistantLogic) appendUserMessage(ctx context.Context, conversationId, message string) error {
	seq, err := l.deps.Messages.SelectNextMessageSeq(ctx, conversationId)
	if err != nil {
		return fmt.Errorf("生成会话 %s 消息序号: %w", conversationId, err)
	}
	turn := &entity.ConversationMessage{
		MessageId:      l.deps.NewId(),
		ConversationId: conversationId,
		Role:           messageRoleUser,
		Content:        message,
		Seq:            seq,
	}
	if err := l.deps.Messages.InsertMessage(ctx, turn); err != nil {
		return fmt.Errorf("写入用户发言: %w", err)
	}
	return nil
}

// appendAssistantMessage 落助手发言，失败只记日志且不回改终态
func (l *assistantLogic) appendAssistantMessage(ctx context.Context, run *entity.AgentRun, content string) {
	seq, err := l.deps.Messages.SelectNextMessageSeq(ctx, run.ConversationId)
	if err != nil {
		logx.Errorf("生成会话 %s 助手消息序号失败: %v", run.ConversationId, err)
		return
	}
	turn := &entity.ConversationMessage{
		MessageId:      l.deps.NewId(),
		ConversationId: run.ConversationId,
		Role:           messageRoleAssistant,
		Content:        content,
		Seq:            seq,
	}
	if err := l.deps.Messages.InsertMessage(ctx, turn); err != nil {
		logx.Errorf("写入会话 %s 助手发言失败: %v", run.ConversationId, err)
	}
}

// finalize 收口：按失权、取消、失败、成功四条路径落库并发唯一终态帧
func (l *assistantLogic) finalize(ctx context.Context, sink *EventSink, run *entity.AgentRun, lost bool, genErr error, partial string, result *vo.RunResult) {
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
	l.finalizeFinished(ctx, sink, run, partial, result)
}

// finalizeLost 失权收口：不写库，按读回状态发终态帧
func (l *assistantLogic) finalizeLost(ctx context.Context, sink *EventSink, run *entity.AgentRun) {
	writeCtx := context.WithoutCancel(ctx)
	read, err := l.deps.Runs.SelectAgentRunById(writeCtx, run.UserId, run.RunId)
	if err != nil || read == nil {
		logx.Errorf("读回轮次 %s 执行权状态失败: %v", run.RunId, err)
		emitTerminalFrame(sink, writeCtx, &vo.RunError{Code: runErrorInternalCode, Msg: claimTakenMessage})
		return
	}
	switch read.Status {
	case enum.RunStatusFinished, enum.RunStatusCancelled:
		emitTerminalFrame(sink, writeCtx, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: read.Status})
	default:
		emitTerminalFrame(sink, writeCtx, &vo.RunError{Code: runErrorInternalCode, Msg: claimTakenMessage})
	}
}

// finalizeCancelled 取消收口：补写半截文本与步数，不写助手发言
func (l *assistantLogic) finalizeCancelled(ctx context.Context, sink *EventSink, run *entity.AgentRun, partial string, steps int32) {
	writeCtx := context.WithoutCancel(ctx)
	l.patchCancelled(writeCtx, run, partial, steps)
	emitTerminalFrame(sink, writeCtx, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: enum.RunStatusCancelled})
}

// finalizeFailed 失败收口：写异常终态，只发 RUN_ERROR
func (l *assistantLogic) finalizeFailed(ctx context.Context, sink *EventSink, run *entity.AgentRun, partial string, steps int32, genErr error) {
	writeCtx := context.WithoutCancel(ctx)
	logx.Errorf("轮次 %s 生成失败: %v", run.RunId, genErr)
	if err := run.TransitTo(enum.RunStatusError, l.deps.Now()); err != nil {
		logx.Errorf("轮次 %s 流转异常终态失败: %v", run.RunId, err)
	}
	finalText := partial
	run.FinalText = &finalText
	run.Steps = steps
	rows, err := l.deps.Runs.UpdateAgentRunTerminal(writeCtx, run)
	switch {
	case err != nil:
		logx.Errorf("写入轮次 %s 异常终态失败: %v", run.RunId, err)
	case rows == 0:
		l.patchCancelledIfCancelled(writeCtx, run, partial, steps)
	}
	emitTerminalFrame(sink, writeCtx, &vo.RunError{Code: runErrorInternalCode, Msg: runFailedMessage})
}

// finalizeFinished 成功收口：CAS 写终态并发 RUN_FINISHED，0 行时按读回状态收口
func (l *assistantLogic) finalizeFinished(ctx context.Context, sink *EventSink, run *entity.AgentRun, partial string, result *vo.RunResult) {
	writeCtx := context.WithoutCancel(ctx)
	steps := stepsOf(result)
	finalText := partial
	if finalText == "" && result != nil {
		finalText = result.FinalText
	}
	if err := run.TransitTo(enum.RunStatusFinished, l.deps.Now()); err != nil {
		logx.Errorf("轮次 %s 流转完成终态失败: %v", run.RunId, err)
	}
	run.FinalText = &finalText
	run.Steps = steps

	status := enum.RunStatusFinished
	rows, err := l.deps.Runs.UpdateAgentRunTerminal(writeCtx, run)
	switch {
	case err != nil:
		logx.Errorf("写入轮次 %s 终态失败: %v", run.RunId, err)
	case rows == 0:
		read, readErr := l.deps.Runs.SelectAgentRunById(writeCtx, run.UserId, run.RunId)
		if readErr != nil {
			logx.Errorf("读回轮次 %s 终态失败: %v", run.RunId, readErr)
		} else if read != nil && read.Status == enum.RunStatusCancelled {
			l.patchCancelled(writeCtx, run, finalText, steps)
			status = enum.RunStatusCancelled
		}
	default:
		l.appendAssistantMessage(writeCtx, run, finalText)
	}
	emitTerminalFrame(sink, writeCtx, &vo.RunFinished{RunId: run.RunId, ConversationId: run.ConversationId, Status: status})
}

// patchCancelledIfCancelled 读回终态，确认已取消时补写半截文本
func (l *assistantLogic) patchCancelledIfCancelled(ctx context.Context, run *entity.AgentRun, partial string, steps int32) {
	read, err := l.deps.Runs.SelectAgentRunById(ctx, run.UserId, run.RunId)
	if err != nil {
		logx.Errorf("读回轮次 %s 终态失败: %v", run.RunId, err)
		return
	}
	if read != nil && read.Status == enum.RunStatusCancelled {
		l.patchCancelled(ctx, run, partial, steps)
	}
}

// patchCancelled 补写取消轮次的半截文本与步数，是否生效由仓储条件保证
func (l *assistantLogic) patchCancelled(ctx context.Context, run *entity.AgentRun, partial string, steps int32) {
	finalText := partial
	patch := &entity.AgentRun{
		RunId:          run.RunId,
		ConversationId: run.ConversationId,
		UserId:         run.UserId,
		Status:         enum.RunStatusCancelled,
		FinalText:      &finalText,
		Steps:          steps,
	}
	if _, err := l.deps.Runs.UpdateAgentRunPartial(ctx, patch); err != nil {
		logx.Errorf("补写轮次 %s 取消文本失败: %v", run.RunId, err)
	}
}

// emitFrame 写非终态帧，失败只记日志，客户端断连不改变本轮终态
func (l *assistantLogic) emitFrame(emit adapter.Emitter, ctx context.Context, e vo.Event) {
	if err := emit.Emit(ctx, e); err != nil {
		logx.Errorf("发送事件 %s 失败: %v", e.Name(), err)
	}
}

// emitTerminalFrame 经事件观测层写收口帧，失败只记日志
func emitTerminalFrame(sink *EventSink, ctx context.Context, e vo.Event) {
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

// normalizeLimit 归一列表条数：非正取默认值，超上限截断
func normalizeLimit(limit int) int {
	if limit <= 0 {
		return defaultListLimit
	}
	if limit > maxListLimit {
		return maxListLimit
	}
	return limit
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
