package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// newWriterFixture 组装终态写入器与可控仓储替身，时钟固定以便断言
func newWriterFixture() (*RunTerminalWriter, *fakeRunRepo) {
	repo := newFakeRunRepo()
	w := NewRunTerminalWriter(repo, func() time.Time {
		return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	})
	return w, repo
}

func TestRunTerminalWriterFinishSuccess(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, err := w.Finish(context.Background(), run, "答案", 3)
	if err != nil {
		t.Fatalf("Finish 返回错误: %v", err)
	}
	if status != enum.RunStatusFinished {
		t.Fatalf("期望 finished，实际 %s", status)
	}
	stored := repo.get("run-1")
	if stored == nil || stored.Status != enum.RunStatusFinished {
		t.Fatalf("存储终态错误: %+v", stored)
	}
	if stored.FinalText == nil || *stored.FinalText != "答案" || stored.Steps != 3 {
		t.Fatalf("终态字段错误: %+v", stored)
	}
	if n := repo.terminalCount(); n != 1 {
		t.Fatalf("期望终态写 1 次，实际 %d", n)
	}
}

func TestRunTerminalWriterFinishRaceCancelled(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	repo.terminalRowsSet = true
	repo.terminalRows = 0
	repo.terminalStoreState = enum.RunStatusCancelled
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, err := w.Finish(context.Background(), run, "半截", 2)
	if err != nil {
		t.Fatalf("Finish 返回错误: %v", err)
	}
	if status != enum.RunStatusCancelled {
		t.Fatalf("CAS 失权应返回 cancelled，实际 %s", status)
	}
	if n := repo.partialCount(); n != 1 {
		t.Fatalf("期望补写半截文本 1 次，实际 %d", n)
	}
}

func TestRunTerminalWriterFinishWriteErr(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	repo.terminalErr = errors.New("db down")
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, err := w.Finish(context.Background(), run, "答案", 1)
	if err == nil {
		t.Fatal("期望返回写错误")
	}
	if status != enum.RunStatusFinished {
		t.Fatalf("写失败应回退到 intended finished，实际 %s", status)
	}
}

func TestRunTerminalWriterFailSuccess(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, err := w.Fail(context.Background(), run, "", 0, errors.New("模型错误"))
	if err != nil {
		t.Fatalf("Fail 返回错误: %v", err)
	}
	if status != enum.RunStatusError {
		t.Fatalf("期望 error，实际 %s", status)
	}
	if stored := repo.get("run-1"); stored == nil || stored.Status != enum.RunStatusError {
		t.Fatalf("存储终态错误: %+v", stored)
	}
}

// TestRunTerminalWriterFailRaceCancelled 校验修复：生成失败且并发取消抢赢 CAS 时，
// 不再对外发 RUN_ERROR，而是补写半截文本并返回 cancelled
func TestRunTerminalWriterFailRaceCancelled(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	repo.terminalRowsSet = true
	repo.terminalRows = 0
	repo.terminalStoreState = enum.RunStatusCancelled
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, err := w.Fail(context.Background(), run, "半截", 1, errors.New("模型错误"))
	if err != nil {
		t.Fatalf("Fail 返回错误: %v", err)
	}
	if status != enum.RunStatusCancelled {
		t.Fatalf("CAS 失权应返回 cancelled，实际 %s", status)
	}
	if n := repo.partialCount(); n != 1 {
		t.Fatalf("期望补写半截文本 1 次，实际 %d", n)
	}
}

func TestRunTerminalWriterFailWriteErr(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	repo.terminalErr = errors.New("db down")
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, err := w.Fail(context.Background(), run, "", 0, errors.New("模型错误"))
	if err == nil {
		t.Fatal("期望返回写错误")
	}
	if status != enum.RunStatusError {
		t.Fatalf("写失败应回退到 intended error，实际 %s", status)
	}
}

func TestRunTerminalWriterCancelWin(t *testing.T) {
	w, repo := newWriterFixture()
	repo.put(entity.NewAgentRun("run-1", "conv-1", "user-1"))
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, won, err := w.Cancel(context.Background(), run)
	if err != nil {
		t.Fatalf("Cancel 返回错误: %v", err)
	}
	if !won {
		t.Fatal("应判定为胜出")
	}
	if status != enum.RunStatusCancelled {
		t.Fatalf("期望 cancelled，实际 %s", status)
	}
	if run.Status != enum.RunStatusCancelled || run.FinishedAt == nil {
		t.Fatalf("内存实体应标记为 cancelled 且带结束时间: %+v", run)
	}
	if stored := repo.get("run-1"); stored == nil || stored.Status != enum.RunStatusCancelled {
		t.Fatalf("存储终态错误: %+v", stored)
	}
	if n := repo.terminalCount(); n != 1 {
		t.Fatalf("期望取消更新 1 次，实际 %d", n)
	}
}

func TestRunTerminalWriterCancelZeroRow(t *testing.T) {
	w, repo := newWriterFixture()
	existing := entity.NewAgentRun("run-1", "conv-1", "user-1")
	existing.Status = enum.RunStatusCancelled
	repo.put(existing)
	repo.terminalRowsSet = true
	repo.terminalRows = 0
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	status, won, err := w.Cancel(context.Background(), run)
	if err != nil {
		t.Fatalf("Cancel 返回错误: %v", err)
	}
	if won {
		t.Fatal("零行不应判定为胜出")
	}
	if status != enum.RunStatusCancelled {
		t.Fatalf("零行应读回 cancelled，实际 %s", status)
	}
	if run.Status == enum.RunStatusCancelled {
		t.Fatal("未胜出不应在内存标记 cancelled")
	}
}

func TestRunTerminalWriterPatchCancelled(t *testing.T) {
	w, repo := newWriterFixture()
	existing := entity.NewAgentRun("run-1", "conv-1", "user-1")
	existing.Status = enum.RunStatusCancelled
	repo.put(existing)
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")

	if err := w.PatchCancelled(context.Background(), run, "半截", 4); err != nil {
		t.Fatalf("PatchCancelled 返回错误: %v", err)
	}
	if n := repo.partialCount(); n != 1 {
		t.Fatalf("期望补写 1 次，实际 %d", n)
	}
}

func TestRunTerminalWriterReadStatus(t *testing.T) {
	w, repo := newWriterFixture()
	run := entity.NewAgentRun("run-1", "conv-1", "user-1")
	repo.put(run)

	status, err := w.ReadStatus(context.Background(), run)
	if err != nil {
		t.Fatalf("ReadStatus 返回错误: %v", err)
	}
	if status != enum.RunStatusRunning {
		t.Fatalf("期望 running，实际 %s", status)
	}

	repo.selectErr = errorx.ErrRunNotFound
	if _, err := w.ReadStatus(context.Background(), run); !errors.Is(err, errorx.ErrRunNotFound) {
		t.Fatalf("期望透传 7003，实际 %v", err)
	}
}
