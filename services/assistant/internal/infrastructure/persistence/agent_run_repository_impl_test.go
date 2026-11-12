package persistence

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// setClause 截取 UPDATE 语句的 SET 片段，用于断言写入列。
func setClause(t *testing.T, sql string) string {
	t.Helper()
	start := strings.Index(sql, " SET ")
	end := strings.Index(sql, " WHERE ")
	if start < 0 || end < start {
		t.Fatalf("无法解析 SET 片段，实际: %s", sql)
	}
	return sql[start:end]
}

// newCancelTerminalRun 构造待取消的轮次：仅置 cancelled 与结束时间，FinalText 为 nil、Steps 为 0（不应写入）
func newCancelTerminalRun() *entity.AgentRun {
	finishedAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	return &entity.AgentRun{
		RunId:      "r-1",
		UserId:     "u-1",
		Status:     enum.RunStatusCancelled,
		FinishedAt: &finishedAt,
	}
}

// newFinishedTerminalRun 构造正常结束的轮次：终态字段齐全，验证统一方法会写入 final_text 与 steps
func newFinishedTerminalRun() *entity.AgentRun {
	text := "最终回答"
	finishedAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	return &entity.AgentRun{
		RunId:      "r-1",
		UserId:     "u-1",
		Status:     enum.RunStatusFinished,
		FinalText:  &text,
		Steps:      5,
		FinishedAt: &finishedAt,
	}
}

func TestUpdateAgentRunTerminalCancel_AffectsOneRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := newCancelTerminalRun()
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(sqlmock.AnyArg(), "cancelled", sqlmock.AnyArg(), "u-1", "r-1", "running", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunTerminal(context.Background(), run)
	if err != nil {
		t.Fatalf("取消运行失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
	}
	assertSQLContains(t, (*captured)[0],
		"UPDATE", "`agent_run`",
		"`status`=?", "`finished_at`=?",
		"user_id = ? AND run_id = ? AND status = ?",
		"`deleted` = ?",
	)
	if set := setClause(t, (*captured)[0]); strings.Contains(set, "final_text") {
		t.Fatalf("取消态语句不应写 final_text，SET 实际: %s", set)
	}
	if set := setClause(t, (*captured)[0]); strings.Contains(set, "steps") {
		t.Fatalf("取消态语句不应写 steps，SET 实际: %s", set)
	}
}

func TestUpdateAgentRunTerminalCancel_AffectsZeroRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := newCancelTerminalRun()
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(sqlmock.AnyArg(), "cancelled", sqlmock.AnyArg(), "u-1", "r-1", "running", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunTerminal(context.Background(), run)
	if err != nil {
		t.Fatalf("取消运行不应返回错误: %v", err)
	}
	if rows != 0 {
		t.Fatalf("期望受影响 0 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
	}
	assertSQLContains(t, (*captured)[0], "status = ?")
}

// TestUpdateAgentRunTerminalFinish_WritesAllColumns 校验统一方法对正常结束态写入 status/final_text/steps/finished_at 全列
func TestUpdateAgentRunTerminalFinish_WritesAllColumns(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := newFinishedTerminalRun()
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(
			sqlmock.AnyArg(), "finished", "最终回答", 5, sqlmock.AnyArg(),
			"u-1", "r-1", "running", sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunTerminal(context.Background(), run)
	if err != nil {
		t.Fatalf("写入终态失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	assertSQLContains(t, (*captured)[0],
		"`status`=?", "`final_text`=?", "`steps`=?", "`finished_at`=?")
}

func TestUpdateAgentRunPartial_AffectsZeroRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	text := "半截回答"
	run := &entity.AgentRun{
		RunId:     "r-1",
		UserId:    "u-1",
		Status:    enum.RunStatusCancelled,
		FinalText: &text,
		Steps:     3,
	}
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \? AND final_text IS NULL.*`).
		WithArgs(sqlmock.AnyArg(), "半截回答", 3, "u-1", "r-1", "cancelled", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunPartial(context.Background(), run)
	if err != nil {
		t.Fatalf("补写半截文本不应返回错误: %v", err)
	}
	if rows != 0 {
		t.Fatalf("期望受影响 0 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
	}
	assertSQLContains(t, (*captured)[0], "final_text IS NULL")
}
