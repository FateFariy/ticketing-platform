package persistence

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
)

func TestInsertTurn_WritesQuestionAndAnswer(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewConversationTurnRepository(infra.NewTxManager(db))
	err := repo.InsertTurn(context.Background(), &entity.ConversationTurn{
		TurnId:         "t-1",
		ConversationId: "c-1",
		UserId:         1001,
		Question:       "问题",
	})
	if err != nil {
		t.Fatalf("写入轮次失败: %v", err)
	}

	sql := (*captured)[0]
	assertSQLContains(t, sql, "INSERT INTO", "`conversation_turn`", "`turn_id`", "`user_id`", "`question`", "`answer`", "`created_at`")
	if strings.Contains(sql, "`seq`") {
		t.Fatalf("轮次写入不应再包含 seq 列，实际: %s", sql)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}

func TestUpdateTurnAnswer_ConditionsOnTurnAndConversation(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewConversationTurnRepository(infra.NewTxManager(db))
	if err := repo.UpdateTurnAnswer(context.Background(), "c-1", "t-1", "回答"); err != nil {
		t.Fatalf("补写回答失败: %v", err)
	}

	sql := (*captured)[0]
	assertSQLContains(t, sql, "UPDATE", "`conversation_turn`", "`answer`", "turn_id = ?", "conversation_id = ?")
	if strings.Contains(sql, "`question`") {
		t.Fatalf("补写回答不应改动 question 列，实际: %s", sql)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}

func TestListTurnByConversation_OrdersByCreatedAtDesc(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{
		"turn_id", "conversation_id", "user_id", "question", "answer", "created_at",
	}))

	repo := NewConversationTurnRepository(infra.NewTxManager(db))
	list, err := repo.ListTurnByConversation(context.Background(), 1001, "c-1", 20)
	if err != nil {
		t.Fatalf("查询轮次失败: %v", err)
	}
	if list == nil || len(list) != 0 {
		t.Fatalf("空结果应返回空切片，实际: %+v", list)
	}

	sql := (*captured)[0]
	assertSQLContains(t, sql, "SELECT", "`conversation_turn`", "ORDER BY created_at DESC", "LIMIT ?", "user_id = ?")
	if strings.Contains(sql, "`seq`") {
		t.Fatalf("轮次列表不应再按 seq 排序，实际: %s", sql)
	}
	if strings.Contains(sql, "EXISTS") {
		t.Fatalf("轮次列表不应再用 EXISTS 子查询，实际: %s", sql)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}
