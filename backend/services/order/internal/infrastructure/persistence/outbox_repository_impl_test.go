package persistence

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

func newTestOutboxRepo(t *testing.T) (*OutboxRepositoryImpl, sqlmock.Sqlmock) {
	t.Helper()
	lastSQL = ""
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(
		func(_, actual string) error {
			lastSQL = actual
			return nil
		})))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{SkipDefaultTransaction: true, NamingStrategy: schema.NamingStrategy{SingularTable: true}})
	if err != nil {
		t.Fatalf("构造 gorm.DB 失败: %v", err)
	}
	return NewOutboxRepository(infra.NewTxManager(db)), mock
}

func messageRows() *sqlmock.Rows {
	next := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	return sqlmock.NewRows([]string{
		"id", "message_id", "message_type", "payload", "status", "retry_count",
		"next_retry_at", "created_at", "updated_at", "deleted",
	}).AddRow(int64(7001), "1001:2", int8(enum.MsgTypeOrderCancelled), []byte(`{"orderNo":1001}`),
		int8(enum.MsgStatusFailed), int8(1), next,
		time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 17, 9, 30, 0, 0, time.UTC), int64(0))
}

// TestOutboxEnqueue 断言按 message_id 幂等插入且冲突时不覆盖
func TestOutboxEnqueue(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(7001, 1))
	at := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	message := &entity.OutboxMessage{
		MessageId:   "1001:2",
		MessageType: enum.MsgTypeOrderCancelled,
		Payload:     []byte(`{"orderNo":1001}`),
		Status:      enum.MsgStatusPending,
		NextRetryAt: &at,
	}
	if err := repo.InsertMessage(context.Background(), message); err != nil {
		t.Fatalf("写入本地消息失败: %v", err)
	}
	for _, part := range []string{"outbox_message", "message_id", "ON DUPLICATE KEY UPDATE"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("插入 SQL 缺少 %q: %s", part, lastSQL)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("sqlmock 期望未满足: %v", err)
	}
}

// TestSelectByMessageId 覆盖命中映射与不存在返回 4008
func TestSelectByMessageId(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	mock.ExpectQuery(".*").WillReturnRows(messageRows())
	got, err := repo.SelectMessageByMessageId(context.Background(), "1001:2")
	if err != nil {
		t.Fatalf("查询本地消息失败: %v", err)
	}
	if got.MessageId != "1001:2" || got.MessageType != enum.MsgTypeOrderCancelled ||
		got.Status != enum.MsgStatusFailed || got.RetryCount != 1 || got.NextRetryAt == nil {
		t.Errorf("本地消息映射错误: %+v", got)
	}
	if !strings.Contains(lastSQL, "message_id") {
		t.Errorf("查询 SQL 应带 message_id 条件: %s", lastSQL)
	}

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if _, err = repo.SelectMessageByMessageId(context.Background(), "9999:2"); !errors.Is(err, errorx.ErrMessageNotFound) {
		t.Errorf("不存在的消息应返回 4008，实际 %v", err)
	}
}

// TestListDue 断言只扫描待投递/失败、未达重试上限且已到期的消息，单次条数有界
func TestListDue(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(".*").WithArgs(0, 3, 10, now, 0, 20).WillReturnRows(messageRows())
	got, err := repo.ListDueMessages(context.Background(), now, 10, 20)
	if err != nil {
		t.Fatalf("扫描到期消息失败: %v", err)
	}
	if len(got) != 1 || got[0].MessageId != "1001:2" {
		t.Errorf("扫描结果错误: %+v", got)
	}
	for _, part := range []string{"status IN (?,?)", "retry_count <", "next_retry_at IS NULL OR next_retry_at", "LIMIT"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("扫描 SQL 缺少 %q: %s", part, lastSQL)
		}
	}
}

// TestClaim 断言只有待投递或失败的消息能被抢占，返回受影响行数
func TestClaim(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))
	rows, err := repo.UpdateMessageClaim(context.Background(), "1001:2")
	if err != nil {
		t.Fatalf("抢占失败: %v", err)
	}
	if rows != 1 {
		t.Errorf("受影响行数 = %d，期望 1", rows)
	}
	for _, part := range []string{"message_id", "status IN (?,?)"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("抢占 SQL 缺少 %q: %s", part, lastSQL)
		}
	}

	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 0))
	if rows, err = repo.UpdateMessageClaim(context.Background(), "1001:2"); err != nil || rows != 0 {
		t.Errorf("未命中应返回 0 行且无错误，rows=%d err=%v", rows, err)
	}
}

// TestMarkMessageState 断言已消费与失败状态推进写入的列
func TestMarkMessageState(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateMessageConsumed(context.Background(), "1001:2"); err != nil {
		t.Fatalf("标记已消费失败: %v", err)
	}
	for _, part := range []string{"message_id", "status"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("已消费 SQL 缺少 %q: %s", part, lastSQL)
		}
	}

	next := time.Date(2026, 11, 17, 10, 1, 0, 0, time.UTC)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateMessageFailed(context.Background(), "1001:2", 2, next); err != nil {
		t.Fatalf("标记投递失败失败: %v", err)
	}
	for _, part := range []string{"retry_count", "next_retry_at", "message_id"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("失败标记 SQL 缺少 %q: %s", part, lastSQL)
		}
	}
}

// TestReclaimExpired 断言回收全部超过租约的已分发消息，不按消息类型过滤
func TestReclaimExpired(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	deadline := time.Date(2026, 11, 17, 9, 59, 0, 0, time.UTC)
	next := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 2))
	rows, err := repo.UpdateMessageReclaimed(context.Background(), deadline, next)
	if err != nil {
		t.Fatalf("回收滞留消息失败: %v", err)
	}
	if rows != 2 {
		t.Errorf("回收行数 = %d，期望 2", rows)
	}
	for _, part := range []string{"status", "updated_at <="} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("回收 SQL 缺少 %q: %s", part, lastSQL)
		}
	}
	if strings.Contains(lastSQL, "message_type") {
		t.Errorf("回收 SQL 不应按消息类型过滤: %s", lastSQL)
	}
}

// TestUpdateMessagePayload 断言条件更新只在待投递时生效，返回受影响行数
func TestUpdateMessagePayload(t *testing.T) {
	repo, mock := newTestOutboxRepo(t)
	payload := []byte(`{"stage":"ready","orderNo":1001}`)
	next := time.Date(2026, 11, 20, 11, 59, 0, 0, time.UTC)

	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))
	rows, err := repo.UpdateMessagePayload(context.Background(), "1001", payload, &next)
	if err != nil {
		t.Fatalf("更新 payload 失败: %v", err)
	}
	if rows != 1 {
		t.Errorf("受影响行数 = %d，期望 1", rows)
	}
	for _, part := range []string{"UPDATE", "payload", "next_retry_at", "message_id", "status = ?"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("条件更新 SQL 缺少 %q: %s", part, lastSQL)
		}
	}

	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 0))
	rows, err = repo.UpdateMessagePayload(context.Background(), "1001", payload, nil)
	if err != nil || rows != 0 {
		t.Errorf("未命中应返回 0 行且无错误，rows=%d err=%v", rows, err)
	}
	if !strings.Contains(lastSQL, "status = ?") {
		t.Errorf("非 PENDING 场景 SQL 仍应带 status 条件: %s", lastSQL)
	}
}
