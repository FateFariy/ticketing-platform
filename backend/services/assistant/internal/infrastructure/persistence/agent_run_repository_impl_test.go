package persistence

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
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

// terminalRunColumns 构造终态写入用例的轮次实体
func terminalRunColumns(status enum.RunStatus, text string, steps int32) *entity.AgentRun {
	finishedAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	return &entity.AgentRun{
		RunId:      "r-1",
		UserId:     1001,
		Status:     status,
		FinalText:  &text,
		Steps:      steps,
		FinishedAt: &finishedAt,
	}
}

// TestUpdateAgentRunTerminal_WritesAllColumns 校验 finished 与 cancelled 均一次写入 status/final_text/steps/finished_at 四列
func TestUpdateAgentRunTerminal_WritesAllColumns(t *testing.T) {
	cases := []struct {
		name   string
		status enum.RunStatus
		text   string
		steps  int32
	}{
		{name: "finished 四列一次写入", status: enum.RunStatusFinished, text: "最终回答", steps: 5},
		{name: "cancelled 半截文本与非零步数", status: enum.RunStatusCancelled, text: "半截回答", steps: 3},
		{name: "cancelled 零步与空文本", status: enum.RunStatusCancelled, text: "", steps: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock, captured := newMockDB(t)
			run := terminalRunColumns(c.status, c.text, c.steps)
			mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
				WithArgs(
					sqlmock.AnyArg(), string(c.status), c.text, c.steps, sqlmock.AnyArg(),
					int64(1001), "r-1", "running", sqlmock.AnyArg(),
				).
				WillReturnResult(sqlmock.NewResult(0, 1))

			rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunTerminal(context.Background(), run)
			if err != nil {
				t.Fatalf("写入终态失败: %v", err)
			}
			if rows != 1 {
				t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
			}
			if len(*captured) != 1 {
				t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
			}
			sql := (*captured)[0]
			assertSQLContains(t, sql,
				"UPDATE", "`agent_run`",
				"user_id = ? AND run_id = ? AND status = ?",
				"`deleted` = ?",
			)
			set := setClause(t, sql)
			for _, column := range []string{"`updated_at`=?", "`status`=?", "`final_text`=?", "`steps`=?", "`finished_at`=?"} {
				if !strings.Contains(set, column) {
					t.Fatalf("SET 缺少列 %s，实际: %s", column, set)
				}
			}
		})
	}
}

// TestUpdateAgentRunTerminal_AffectsZeroRow 校验非 running 时 CAS 未命中返回 0 行且不报错
func TestUpdateAgentRunTerminal_AffectsZeroRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := terminalRunColumns(enum.RunStatusCancelled, "半截回答", 3)
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(
			sqlmock.AnyArg(), "cancelled", "半截回答", int32(3), sqlmock.AnyArg(),
			int64(1001), "r-1", "running", sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunTerminal(context.Background(), run)
	if err != nil {
		t.Fatalf("非 running 条件未命中不应返回错误: %v", err)
	}
	if rows != 0 {
		t.Fatalf("期望受影响 0 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
	}
	// 0 行由调用方视为已被其他路径终结，SQL 必须保留 status = running 的 CAS 条件。
	assertSQLContains(t, (*captured)[0], "user_id = ? AND run_id = ? AND status = ?", "`deleted` = ?")
}

// TestUpdateAgentRunTerminal_DBError 校验数据库错误被包装为带运行 ID 的中文上下文且保留错误链
func TestUpdateAgentRunTerminal_DBError(t *testing.T) {
	db, mock, _ := newMockDB(t)
	dbErr := errors.New("db down")
	mock.ExpectExec(`UPDATE .*agent_run.* SET .* WHERE .*user_id = \? AND run_id = \? AND status = \?.*`).
		WithArgs(
			sqlmock.AnyArg(), "finished", "最终回答", int32(5), sqlmock.AnyArg(),
			int64(1001), "r-1", "running", sqlmock.AnyArg(),
		).
		WillReturnError(dbErr)

	rows, err := NewAgentRunRepository(infra.NewTxManager(db)).UpdateAgentRunTerminal(context.Background(), terminalRunColumns(enum.RunStatusFinished, "最终回答", 5))
	if err == nil || !strings.Contains(err.Error(), "更新运行 r-1 终态") || !errors.Is(err, dbErr) {
		t.Fatalf("更新终态错误应保留上下文与错误链，实际 rows=%d err=%v", rows, err)
	}
	if rows != 0 {
		t.Fatalf("数据库出错时受影响行数应为 0，实际 %d", rows)
	}
}

// TestUpsertAgentRun_OneStatement 校验运行记录以单条 INSERT ... ON DUPLICATE KEY UPDATE 写入并只刷新终态四列
func TestUpsertAgentRun_OneStatement(t *testing.T) {
	db, mock, captured := newMockDB(t)
	run := terminalRunColumns(enum.RunStatusFinished, "最终回答", 5)
	run.ConversationId = "c-1"
	mock.ExpectExec(`INSERT INTO .*agent_run.* ON DUPLICATE KEY UPDATE .*`).
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			"r-1", "c-1", int64(1001), "finished", "最终回答", int32(5), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := NewAgentRunRepository(infra.NewTxManager(db)).UpsertAgentRun(context.Background(), run); err != nil {
		t.Fatalf("写入运行记录失败: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
	}
	sql := (*captured)[0]
	assertSQLContains(t, sql, "INSERT INTO", "`agent_run`", "ON DUPLICATE KEY UPDATE")
	for _, column := range []string{"`status`", "`final_text`", "`steps`", "`finished_at`"} {
		if !strings.Contains(sql, column+"=VALUES("+column+")") {
			t.Fatalf("冲突更新缺少列 %s，实际: %s", column, sql)
		}
	}
}

// TestUpsertAgentRun_DBError 校验运行记录写入失败保留运行 ID 上下文与错误链
func TestUpsertAgentRun_DBError(t *testing.T) {
	db, mock, _ := newMockDB(t)
	dbErr := errors.New("db down")
	mock.ExpectExec(`INSERT INTO .*agent_run.* ON DUPLICATE KEY UPDATE .*`).
		WillReturnError(dbErr)

	err := NewAgentRunRepository(infra.NewTxManager(db)).
		UpsertAgentRun(context.Background(), terminalRunColumns(enum.RunStatusFinished, "最终回答", 5))
	if err == nil || !strings.Contains(err.Error(), "写入运行 r-1") || !errors.Is(err, dbErr) {
		t.Fatalf("写入运行记录错误应保留上下文与错误链，实际 err=%v", err)
	}
}

// TestSelectAgentRunById_ScansRow 校验按用户与运行 ID 查询并扫描终态字段
func TestSelectAgentRunById_ScansRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	text := "最终回答"
	finishedAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	mock.ExpectQuery(`SELECT .* FROM .*agent_run.* WHERE .*user_id = \? AND run_id = \?.*`).
		WillReturnRows(sqlmock.NewRows([]string{
			"run_id", "conversation_id", "user_id", "status", "final_text", "steps", "finished_at",
		}).AddRow("r-1", "c-1", 1001, "finished", text, 5, finishedAt))

	run, err := NewAgentRunRepository(infra.NewTxManager(db)).SelectAgentRunById(context.Background(), 1001, "r-1")
	if err != nil {
		t.Fatalf("查询运行记录失败: %v", err)
	}
	if run == nil {
		t.Fatal("命中运行记录时结果不能为空")
	}
	if run.RunId != "r-1" || run.ConversationId != "c-1" || run.UserId != 1001 || run.Status != enum.RunStatusFinished {
		t.Fatalf("运行记录字段不符: %+v", run)
	}
	if run.FinalText == nil || *run.FinalText != text || run.Steps != 5 || run.FinishedAt == nil || !run.FinishedAt.Equal(finishedAt) {
		t.Fatalf("运行终态字段不符: %+v", run)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
	}
	assertSQLContains(t, (*captured)[0], "SELECT", "`agent_run`", "user_id = ? AND run_id = ?", "`deleted` = ?")
}

// TestSelectAgentRunById_NotFound 校验未命中时返回运行不存在哨兵
func TestSelectAgentRunById_NotFound(t *testing.T) {
	db, mock, _ := newMockDB(t)
	mock.ExpectQuery(`SELECT .* FROM .*agent_run.* WHERE .*user_id = \? AND run_id = \?.*`).
		WillReturnRows(sqlmock.NewRows([]string{
			"run_id", "conversation_id", "user_id", "status", "final_text", "steps", "finished_at",
		}))

	run, err := NewAgentRunRepository(infra.NewTxManager(db)).SelectAgentRunById(context.Background(), 1001, "r-missing")
	if err != errorx.ErrRunNotFound {
		t.Fatalf("期望 ErrRunNotFound，实际 run=%+v err=%v", run, err)
	}
	if run != nil {
		t.Fatalf("未命中时结果应为空，实际 %+v", run)
	}
}

// TestSelectAgentRunById_DBError 校验查询错误保留运行 ID 上下文与错误链
func TestSelectAgentRunById_DBError(t *testing.T) {
	db, mock, _ := newMockDB(t)
	dbErr := errors.New("db down")
	mock.ExpectQuery(`SELECT .* FROM .*agent_run.* WHERE .*user_id = \? AND run_id = \?.*`).
		WillReturnError(dbErr)

	run, err := NewAgentRunRepository(infra.NewTxManager(db)).SelectAgentRunById(context.Background(), 1001, "r-1")
	if err == nil || !strings.Contains(err.Error(), "查询运行 r-1") || !errors.Is(err, dbErr) {
		t.Fatalf("查询运行记录错误应保留上下文与错误链，实际 run=%+v err=%v", run, err)
	}
	if run != nil {
		t.Fatalf("查询出错时结果应为空，实际 %+v", run)
	}
}
