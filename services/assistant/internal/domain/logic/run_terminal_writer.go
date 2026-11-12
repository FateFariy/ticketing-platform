package logic

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// RunTerminalWriter 收口轮次终态落库与 CAS 补偿，以 DB 为唯一真相
// 所有终态写入在 CAS 失权（rows==0）时一律读回实际状态并据之收口，避免各 finalize 分支间补偿逻辑漂移
type RunTerminalWriter struct {
	runs adapter.AgentRunRepository
	now  func() time.Time
}

// NewRunTerminalWriter 构造终态写入器；nil 依赖直接 panic（装配期错误不静默）
func NewRunTerminalWriter(runs adapter.AgentRunRepository, now func() time.Time) *RunTerminalWriter {
	return &RunTerminalWriter{runs: runs, now: now}
}

// Finish 写入 finished 终态；CAS 被取消抢赢时补写半截文本并改返回 cancelled
// 返回对外应发的终态（finished 或 cancelled），调用方据此发帧
func (w *RunTerminalWriter) Finish(ctx context.Context, run *entity.AgentRun, finalText string, steps int32) (enum.RunStatus, error) {
	run.FinalText = &finalText
	run.Steps = steps
	if err := run.TransitTo(enum.RunStatusFinished, w.now()); err != nil {
		logx.Errorf("轮次 %s 流转完成终态失败: %v", run.RunId, err)
	}
	return w.writeTerminal(ctx, run, enum.RunStatusFinished)
}

// Fail 写入 error 终态；CAS 被取消抢赢时补写半截文本并改返回 cancelled，返回对外应发的终态（error 或 cancelled），调用方据此发帧
func (w *RunTerminalWriter) Fail(ctx context.Context, run *entity.AgentRun, finalText string, steps int32, genErr error) (enum.RunStatus, error) {
	if genErr != nil {
		logx.Errorf("轮次 %s 生成失败: %v", run.RunId, genErr)
	}
	run.FinalText = &finalText
	run.Steps = steps
	if err := run.TransitTo(enum.RunStatusError, w.now()); err != nil {
		logx.Errorf("轮次 %s 流转异常终态失败: %v", run.RunId, err)
	}
	return w.writeTerminal(ctx, run, enum.RunStatusError)
}

// Cancel 主动取消置终态：仅当仍 running 时写 cancelled（won=true）；rows==0 读回返回实际终态（won=false）
// 供 CancelRun 复用，统一 CAS 语义；不补写半截文本（由 PatchCancelled 负责）
// 终态由领域在 patch 上显式置为 cancelled 后复用统一的 UpdateAgentRunTerminal，WHERE status='running' 守卫仍落在仓储
// 仅胜出（rows==1）时回写内存实体状态，失权路径保持入参实体不变，确保幂等与竞态读回契约不被破坏
func (w *RunTerminalWriter) Cancel(ctx context.Context, run *entity.AgentRun) (enum.RunStatus, bool, error) {
	now := w.now()
	patch := &entity.AgentRun{
		RunId:          run.RunId,
		ConversationId: run.ConversationId,
		UserId:         run.UserId,
		Status:         enum.RunStatusCancelled,
		FinishedAt:     utils.Pointer(now),
	}
	rows, err := w.runs.UpdateAgentRunTerminal(ctx, patch)
	if err != nil {
		logx.Errorf("取消轮次 %s 失败: %v", run.RunId, err)
		return run.Status, false, err
	}
	if rows == 1 {
		run.Status = enum.RunStatusCancelled
		run.FinishedAt = utils.Pointer(now)
		return enum.RunStatusCancelled, true, nil
	}
	read, readErr := w.runs.SelectAgentRunById(ctx, run.UserId, run.RunId)
	if readErr != nil {
		logx.Errorf("读回轮次 %s 终态失败: %v", run.RunId, readErr)
		return run.Status, false, readErr
	}
	return read.Status, false, nil
}

// PatchCancelled 生成被取消且 DB 已为 cancelled 时，仅补写半截文本与步数（UpdateAgentRunPartial）
// 供 finalizeCancelled 与 writeTerminal 的取消竞态补偿复用
func (w *RunTerminalWriter) PatchCancelled(ctx context.Context, run *entity.AgentRun, finalText string, steps int32) error {
	patch := &entity.AgentRun{
		RunId:          run.RunId,
		ConversationId: run.ConversationId,
		UserId:         run.UserId,
		Status:         enum.RunStatusCancelled,
		FinalText:      &finalText,
		Steps:          steps,
	}
	if _, err := w.runs.UpdateAgentRunPartial(ctx, patch); err != nil {
		logx.Errorf("补写轮次 %s 取消文本失败: %v", run.RunId, err)
		return err
	}
	return nil
}

// patchCancelled 内部封装，忽略补写错误（失败只记日志，不影响收口帧）
func (w *RunTerminalWriter) patchCancelled(ctx context.Context, run *entity.AgentRun, finalText string, steps int32) {
	_ = w.PatchCancelled(ctx, run, finalText, steps)
}

// ReadStatus 失权/竞争时读回实际状态
func (w *RunTerminalWriter) ReadStatus(ctx context.Context, run *entity.AgentRun) (enum.RunStatus, error) {
	read, err := w.runs.SelectAgentRunById(ctx, run.UserId, run.RunId)
	if err != nil {
		return "", err
	}
	return read.Status, nil
}

// writeTerminal 执行终态 CAS 写并在失权时读回收口；返回对外的有效终态
func (w *RunTerminalWriter) writeTerminal(ctx context.Context, run *entity.AgentRun, intended enum.RunStatus) (enum.RunStatus, error) {
	rows, err := w.runs.UpdateAgentRunTerminal(ctx, run)
	if err != nil {
		logx.Errorf("写入轮次 %s 终态失败: %v", run.RunId, err)
		return intended, err
	}
	if rows == 1 {
		return intended, nil
	}
	// CAS 落空：并发终态（通常是取消）已抢先落库，读回真实状态收口
	read, readErr := w.runs.SelectAgentRunById(ctx, run.UserId, run.RunId)
	if readErr != nil {
		logx.Errorf("读回轮次 %s 终态失败: %v", run.RunId, readErr)
		return intended, nil
	}
	if read.Status == enum.RunStatusCancelled {
		w.patchCancelled(ctx, run, *run.FinalText, run.Steps)
		return enum.RunStatusCancelled, nil
	}
	return read.Status, nil
}
