package persistence

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// newMockDB 构造 sqlmock 与 gorm.DB，并记录每条实际执行的 SQL 以便断言语句形状。
func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, *[]string) {
	t.Helper()
	captured := &[]string{}
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(
		func(expectedSQL, actualSQL string) error {
			*captured = append(*captured, actualSQL)
			return sqlmock.QueryMatcherRegexp.Match(expectedSQL, actualSQL)
		})))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		SkipDefaultTransaction: true,
		NamingStrategy:         schema.NamingStrategy{SingularTable: true},
	})
	if err != nil {
		t.Fatalf("构造 gorm.DB 失败: %v", err)
	}
	return db, mock, captured
}

// assertSQLContains 断言实际 SQL 包含全部片段。
func assertSQLContains(t *testing.T, sql string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(sql, fragment) {
			t.Fatalf("SQL 缺少 %q，实际: %s", fragment, sql)
		}
	}
}

// newClaimedConversation 构造持有执行权的会话聚合。
func newClaimedConversation(claimedAt time.Time) *entity.Conversation {
	owner := "instance-a"
	expireAt := claimedAt.Add(90 * time.Second)
	return &entity.Conversation{
		ConversationId: "s-1",
		UserId:         1001,
		ClaimedBy:      &owner,
		ClaimedAt:      &claimedAt,
		ClaimExpireAt:  &expireAt,
	}
}

func TestUpdateConversationClaim_AffectsOneRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	conversation := newClaimedConversation(now)
	mock.ExpectExec(`UPDATE .*conversation.* SET .*claimed_by.*claimed_at.*claim_expire_at.* WHERE .*conversation_id = \? AND \(claimed_by IS NULL OR claim_expire_at < \?\).*`).
		WithArgs(sqlmock.AnyArg(), "instance-a", sqlmock.AnyArg(), sqlmock.AnyArg(), "s-1", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewConversationRepository(infra.NewTxManager(db)).UpdateConversationClaim(context.Background(), conversation)
	if err != nil {
		t.Fatalf("抢占会话失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
	}
	assertSQLContains(t, (*captured)[0],
		"UPDATE", "`conversation`",
		"`claimed_by`=?", "`claimed_at`=?", "`claim_expire_at`=?",
		"conversation_id = ? AND (claimed_by IS NULL OR claim_expire_at < ?)",
		"`deleted` = ?",
	)
	// 时钟由调用方注入，SQL 内不得使用数据库时钟。
	if strings.Contains((*captured)[0], "NOW()") {
		t.Fatalf("抢占语句不应使用数据库时钟，实际: %s", (*captured)[0])
	}
}

func TestUpdateConversationClaim_AffectsZeroRow(t *testing.T) {
	db, mock, captured := newMockDB(t)
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	conversation := newClaimedConversation(now)
	mock.ExpectExec(`UPDATE .*conversation.* SET .* WHERE .*conversation_id = \? AND \(claimed_by IS NULL OR claim_expire_at < \?\).*`).
		WithArgs(sqlmock.AnyArg(), "instance-a", sqlmock.AnyArg(), sqlmock.AnyArg(), "s-1", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewConversationRepository(infra.NewTxManager(db)).UpdateConversationClaim(context.Background(), conversation)
	if err != nil {
		t.Fatalf("抢占会话不应返回错误: %v", err)
	}
	if rows != 0 {
		t.Fatalf("期望受影响 0 行，实际 %d 行", rows)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
	}
	// 0 行由应用层映射为 6001，SQL 必须保留租约过期后可接管的 CAS 条件。
	assertSQLContains(t, (*captured)[0], "claimed_by IS NULL OR claim_expire_at < ?")
}

func TestUpdateConversationClaim_NilClaimFields(t *testing.T) {
	db, mock, _ := newMockDB(t)
	conversation := &entity.Conversation{ConversationId: "s-1", UserId: 1001}

	if _, err := NewConversationRepository(infra.NewTxManager(db)).UpdateConversationClaim(context.Background(), conversation); err == nil {
		t.Fatal("执行权字段为空时期望返回错误")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("不应产生 SQL: %v", err)
	}
}

func TestUpdateConversationLease_ConditionOnOwner(t *testing.T) {
	db, mock, captured := newMockDB(t)
	leaseExpireAt := time.Date(2026, 3, 1, 10, 1, 0, 0, time.Local)
	mock.ExpectExec(`UPDATE .*conversation.* SET .*claim_expire_at.* WHERE .*conversation_id = \? AND claimed_by = \?.*`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), "s-1", "instance-a", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewConversationRepository(infra.NewTxManager(db)).UpdateConversationLease(context.Background(), "s-1", "instance-a", leaseExpireAt)
	if err != nil {
		t.Fatalf("续租失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	assertSQLContains(t, (*captured)[0], "`claim_expire_at`=?", "conversation_id = ? AND claimed_by = ?")
}

func TestDeleteConversationClaim_ConditionOnOwner(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(`UPDATE .*conversation.* SET .*claimed_by.*claimed_at.*claim_expire_at.* WHERE .*conversation_id = \? AND claimed_by = \?.*`).
		WithArgs(sqlmock.AnyArg(), nil, nil, nil, "s-1", "instance-a", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewConversationRepository(infra.NewTxManager(db)).DeleteConversationClaim(context.Background(), "s-1", "instance-a")
	if err != nil {
		t.Fatalf("释放执行权失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	assertSQLContains(t, (*captured)[0],
		"`claimed_by`=?", "`claimed_at`=?", "`claim_expire_at`=?",
		"conversation_id = ? AND claimed_by = ?",
	)
}

// TestInsertConversation_ConflictOnUser 断言按 user_id 唯一键冲突时不做任何改动，且不写 title 列
func TestInsertConversation_ConflictOnUser(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(".*").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "c-1", int64(1001), nil, nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := NewConversationRepository(infra.NewTxManager(db)).InsertConversation(context.Background(),
		&entity.Conversation{ConversationId: "c-1", UserId: 1001})
	if err != nil {
		t.Fatalf("插入会话失败: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条: %v", len(*captured), *captured)
	}
	assertSQLContains(t, (*captured)[0],
		"INSERT INTO", "`conversation`", "`conversation_id`", "`user_id`",
		"ON DUPLICATE KEY UPDATE", "`user_id`=`user_id`",
	)
	if strings.Contains((*captured)[0], "title") {
		t.Fatalf("插入语句不应包含 title 列，实际: %s", (*captured)[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}

// TestSelectConversationByUser_NotFound 按用户查询唯一会话，未命中映射为 ErrRunNotFound
func TestSelectConversationByUser_NotFound(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"conversation_id", "user_id"}))

	conv, err := NewConversationRepository(infra.NewTxManager(db)).SelectConversationByUser(context.Background(), 1001)
	if err != errorx.ErrRunNotFound {
		t.Fatalf("期望 ErrRunNotFound，实际 conv=%+v err=%v", conv, err)
	}
	assertSQLContains(t, (*captured)[0], "SELECT", "`conversation`", "user_id = ?", "`deleted`")
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}
