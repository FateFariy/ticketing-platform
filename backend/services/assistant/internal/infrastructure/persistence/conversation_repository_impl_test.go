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

// conversationListColumns 会话列表查询返回的列
var conversationListColumns = []string{"conversation_id", "title", "updated_at"}

// expectConversationListQuery 设置会话列表查询的空结果
func expectConversationListQuery(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows(conversationListColumns))
}

// TestListConversationsByUser_SQLShape 断言只查会话表一条 SQL，按更新时间倒序并带 limit，无 JOIN/GROUP BY 聚合
func TestListConversationsByUser_SQLShape(t *testing.T) {
	db, mock, captured := newMockDB(t)
	expectConversationListQuery(mock)

	list, err := NewConversationRepository(infra.NewTxManager(db)).ListConversationsByUser(context.Background(), 1001, 7)
	if err != nil {
		t.Fatalf("查询会话列表失败: %v", err)
	}
	if list == nil || len(list) != 0 {
		t.Fatalf("空结果应返回空切片，实际: %+v", list)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
	}
	assertSQLContains(t, (*captured)[0],
		"SELECT", "`conversation`", "user_id = ?", "`deleted`",
		"ORDER BY updated_at DESC", "LIMIT ?",
	)
	for _, forbidden := range []string{"JOIN", "GROUP BY", "COUNT(", "CASE WHEN", "COALESCE", "question", "conversation_turn"} {
		if strings.Contains((*captured)[0], forbidden) {
			t.Fatalf("查询不应包含 %q，实际: %s", forbidden, (*captured)[0])
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}

// TestListConversationsByUser_NonPositiveLimit limit 非正数直接返回空切片且不触发查询
func TestListConversationsByUser_NonPositiveLimit(t *testing.T) {
	for _, limit := range []int{0, -1} {
		db, mock, _ := newMockDB(t)
		list, err := NewConversationRepository(infra.NewTxManager(db)).ListConversationsByUser(context.Background(), 1001, limit)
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

// TestListConversationsByUser_ScansEntity 验证会话行按列扫描进实体，标题与更新时间一一映射
func TestListConversationsByUser_ScansEntity(t *testing.T) {
	db, mock, _ := newMockDB(t)
	updatedAt := time.Date(2026, 3, 1, 10, 30, 0, 0, time.UTC)
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows(conversationListColumns).
		AddRow("c-1", "正常问答", updatedAt))

	list, err := NewConversationRepository(infra.NewTxManager(db)).ListConversationsByUser(context.Background(), 1001, 20)
	if err != nil {
		t.Fatalf("查询会话列表失败: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("期望 1 条会话，实际 %d 条", len(list))
	}
	if list[0].ConversationId != "c-1" || list[0].Title != "正常问答" || !list[0].UpdatedAt.Equal(updatedAt) {
		t.Fatalf("会话字段扫描不符: %+v", list[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("SQL 期望未满足: %v", err)
	}
}

// TestUpdateConversationTitle_OnlyWhenEmpty 标题仅为空时更新，返回真实受影响行数
func TestUpdateConversationTitle_OnlyWhenEmpty(t *testing.T) {
	for _, tt := range []struct {
		name string
		rows int64
	}{
		{name: "首次写入命中", rows: 1},
		{name: "已有标题不改写", rows: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, captured := newMockDB(t)
			mock.ExpectExec(".*").
				WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), "c-1", "", sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(0, tt.rows))

			rows, err := NewConversationRepository(infra.NewTxManager(db)).
				UpdateConversationTitle(context.Background(), "c-1", "话剧推荐")
			if err != nil {
				t.Fatalf("更新标题失败: %v", err)
			}
			if rows != tt.rows {
				t.Fatalf("期望受影响 %d 行，实际 %d 行", rows, tt.rows)
			}
			assertSQLContains(t, (*captured)[0],
				"UPDATE", "`conversation`", "`title`=?", "conversation_id = ?", "title = ?", "`deleted` = ?",
			)
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("SQL 期望未满足: %v", err)
			}
		})
	}
}
