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

// newCancelledRun 构造待取消的轮次，FinalText 非空用于验证取消语句不写该列。
func newCancelledRun() *entity.AgentRun {
	text := "不应写入的文本"
	finishedAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	return &entity.AgentRun{
		RunId:      "r-1",
		UserId:     "u-1",
		Status:     enum.RunStatusCancelled,
		FinalText:  &text,
		FinishedAt: &finishedAt,
	}
}

func TestUpdateAgentRunCancelled_AffectsOneRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := newCancelledRun()
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(sqlmock.AnyArg(), "cancelled", sqlmock.AnyArg(), "u-1", "r-1", "running", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunCancelled(context.Background(), run)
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
		t.Fatalf("取消语句不应写 final_text，SET 实际: %s", set)
	}
}

func TestUpdateAgentRunCancelled_AffectsZeroRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := newCancelledRun()
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(sqlmock.AnyArg(), "cancelled", sqlmock.AnyArg(), "u-1", "r-1", "running", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunCancelled(context.Background(), run)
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

func TestUpdateAgentRunPartial_WritesZeroSteps(t *testing.T) {
	db, mock, captured := newMockDB(t)
	text := "半截回答"
	run := &entity.AgentRun{
		RunId:     "r-1",
		UserId:    "u-1",
		Status:    enum.RunStatusCancelled,
		FinalText: &text,
		Steps:     0,
	}
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \? AND final_text IS NULL.*`).
		WithArgs(sqlmock.AnyArg(), "半截回答", 0, "u-1", "r-1", "cancelled", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunPartial(context.Background(), run)
	if err != nil {
		t.Fatalf("补写半截文本失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
	}
	assertSQLContains(t, (*captured)[0],
		"UPDATE", "`agent_run`",
		"`final_text`=?", "`steps`=?",
		"user_id = ? AND run_id = ? AND status = ? AND final_text IS NULL",
		"`deleted` = ?",
	)
	if set := setClause(t, (*captured)[0]); strings.Contains(set, "status") {
		t.Fatalf("补写语句不应回改 status，SET 实际: %s", set)
	}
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
