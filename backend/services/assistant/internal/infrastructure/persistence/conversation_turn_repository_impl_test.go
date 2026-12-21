package persistence

import (
	"context"
	"strings"
	"testing"
	"time"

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

func TestListTurnByUser_CreatedAtLowerBound(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{
		"turn_id", "conversation_id", "user_id", "question", "answer", "created_at",
	}))

	since := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	repo := NewConversationTurnRepository(infra.NewTxManager(db))
	list, err := repo.ListTurnByUser(context.Background(), 1001, 20, since)
	if err != nil {
		t.Fatalf("查询轮次失败: %v", err)
	}
	if list == nil || len(list) != 0 {
		t.Fatalf("空结果应返回空切片，实际: %+v", list)
	}

	sql := (*captured)[0]
	assertSQLContains(t, sql,
		"SELECT", "`conversation_turn`", "user_id = ?", "created_at >= ?",
		"ORDER BY created_at DESC", "LIMIT ?", "`deleted`",
	)
	for _, forbidden := range []string{"conversation_id = ?", "EXISTS", "`seq`"} {
		if strings.Contains(sql, forbidden) {
			t.Fatalf("轮次列表不应包含 %q，实际: %s", forbidden, sql)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}

func TestListTurnByUser_NonPositiveLimit(t *testing.T) {
	for _, limit := range []int{0, -1} {
		db, mock, _ := newMockDB(t)
		list, err := NewConversationTurnRepository(infra.NewTxManager(db)).
			ListTurnByUser(context.Background(), 1001, limit, time.Now())
		if err != nil {
			t.Fatalf("limit=%d 不应返回错误: %v", limit, err)
		}
		if list == nil || len(list) != 0 {
			t.Fatalf("limit=%d 应返回空切片，实际: %+v", limit, list)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("limit=%d 不应产生 SQL: %v", limit, err)
		}
	}
}

func TestDeleteTurnsBefore_SoftDeleteByUserAndCreatedAt(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(".*").
		WithArgs(sqlmock.AnyArg(), int64(1001), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 3))

	since := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	rows, err := NewConversationTurnRepository(infra.NewTxManager(db)).DeleteTurnsBefore(context.Background(), 1001, since)
	if err != nil {
		t.Fatalf("软清理轮次失败: %v", err)
	}
	if rows != 3 {
		t.Fatalf("期望受影响 3 行，实际 %d 行", rows)
	}
	assertSQLContains(t, (*captured)[0],
		"UPDATE", "`conversation_turn`", "`deleted`=?",
		"user_id = ?", "created_at < ?", "`deleted` = ?",
	)
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}
