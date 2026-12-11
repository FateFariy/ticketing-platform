package persistence

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

// newTestDB 用 sqlmock 构造不连真实数据库的 *gorm.DB，并注册关闭清理
func newTestDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		// 测试直接断言单条 SQL，跳过 GORM 默认的写事务包装
		SkipDefaultTransaction: true,
		// 与生产 mysql.go 一致：全局单数表名，避免 GORM 默认复数化 user(s)/ticket_user(s)
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
	})
	if err != nil {
		t.Fatalf("构造 gorm.DB 失败: %v", err)
	}
	return db, mock
}

// TestInsertUser_DuplicateMobile 验证唯一索引冲突被转换为 ErrUserExist
func TestInsertUser_DuplicateMobile(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	mock.ExpectExec("INSERT INTO .user.").
		WillReturnError(&gomysql.MySQLError{Number: 1062, Message: "Duplicate entry '13800138000' for key 'uk_mobile'"})

	err := repo.InsertUser(context.Background(), &entity.User{Name: "张三", Mobile: "13800138000"})
	if !errors.Is(err, errorx.ErrUserExist) {
		t.Fatalf("期望 ErrUserExist，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestInsertUser_Success 验证插入成功时生成非零 UserId 并回写入参实体
func TestInsertUser_Success(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	u := &entity.User{Name: "张三", Mobile: "13800138000"}
	mock.ExpectExec("INSERT INTO .user.").
		WillReturnResult(sqlmock.NewResult(1, 1))

	if err := repo.InsertUser(context.Background(), u); err != nil {
		t.Fatalf("插入用户失败: %v", err)
	}
	if u.UserId == 0 {
		t.Fatalf("期望 UserId 被回写为非零值，实际为 0")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestInsertTicketUser_Success 验证插入成功时主键由公共模型 BeforeCreate 生成雪花并回写入参实体
func TestInsertTicketUser_Success(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	tu := &entity.TicketUser{UserId: 1001, RelName: "李四", IdType: 1, IdNumber: "110101199001011234"}
	mock.ExpectExec("INSERT INTO .ticket_user.").
		WillReturnResult(sqlmock.NewResult(1, 1))

	if err := repo.InsertTicketUser(context.Background(), tu); err != nil {
		t.Fatalf("插入购票人失败: %v", err)
	}
	if tu.ID == 0 {
		t.Fatalf("期望购票人 ID 由 BeforeCreate 生成并回写为非零值，实际为 0")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestSelectUserById_NotFound 验证查询未命中返回 ErrUserNotFound，且软删除条件由 GORM 自动追加
func TestSelectUserById_NotFound(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	mock.ExpectQuery("SELECT .+ FROM .user. WHERE user_id = \\? AND .+ = \\? ORDER BY .+ LIMIT \\?").
		// First 会追加软删除条件（deleted = 0）与 ORDER BY 主键、LIMIT ?（第三个参数）
		WithArgs(int64(123), int64(0), 1).
		WillReturnRows(sqlmock.NewRows([]string{
			"user_id", "name", "rel_name", "mobile", "gender", "password",
			"id_number", "address", "created_at", "updated_at", "deleted",
		}))

	got, err := repo.SelectUserById(context.Background(), 123)
	if got != nil {
		t.Fatalf("期望返回 nil 实体，实际: %+v", got)
	}
	if !errors.Is(err, errorx.ErrUserNotFound) {
		t.Fatalf("期望 ErrUserNotFound，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestSelectTicketUsersByUserId_FiltersDeleted 验证查询不手写状态条件，软删除由 GORM 自动过滤且结果正确转换
func TestSelectTicketUsersByUserId_FiltersDeleted(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "user_id", "rel_name", "id_type", "id_number", "created_at", "updated_at", "deleted",
	}).
		AddRow(int64(11), int64(1001), "张三", int32(1), "110101199001011234", now, now, int64(0)).
		AddRow(int64(12), int64(1001), "李四", int32(5), "E12345678", now, now, int64(0))
	mock.ExpectQuery("SELECT .+ FROM .ticket_user. WHERE user_id = \\? AND .+ = \\? ORDER BY id").
		WithArgs(int64(1001), int64(0)).
		WillReturnRows(rows)

	got, err := repo.SelectTicketUsersByUserId(context.Background(), 1001)
	if err != nil {
		t.Fatalf("查询购票人失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("期望返回 2 条，实际 %d 条", len(got))
	}
	if got[0].ID != 11 || got[1].RelName != "李四" {
		t.Fatalf("转换结果不符合预期: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestCountValidTicketUserByIds_EmptyIDs 验证空 ids 直接返回 0 且不发起任何查询
func TestCountValidTicketUserByIds_EmptyIDs(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	cnt, err := repo.CountValidTicketUserByIds(context.Background(), 1001, nil)
	if err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("期望 0，实际 %d", cnt)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("空 ids 不应发起查询: %v", err)
	}
}

// TestDeleteTicketUserById_NotAffected 验证影响 0 行时返回 ErrTicketUserNotFound
func TestDeleteTicketUserById_NotAffected(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	// 断言条件含归属用户：GORM 生成的 SQL 形如 WHERE (id = ? AND user_id = ?) AND deleted = ?
	mock.ExpectExec("UPDATE .ticket_user. SET .+ WHERE .*id = \\? AND user_id = \\?").
		// SET 的 deleted 时间戳由 GORM 软删除自动写入，无法预知具体值；随后是 WHERE 的 id、user_id 与 deleted 条件
		WithArgs(sqlmock.AnyArg(), int64(9001), int64(1001), int64(0)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.DeleteTicketUserById(context.Background(), 1001, 9001)
	if !errors.Is(err, errorx.ErrTicketUserNotFound) {
		t.Fatalf("期望 ErrTicketUserNotFound，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestDeleteTicketUserById_ScopedByUserId 验证删除条件带归属用户：仅命中归属当前用户的未删除记录，
// 影响 0 行（含「他人购票人」场景）统一返回 ErrTicketUserNotFound
func TestDeleteTicketUserById_ScopedByUserId(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewUserRepository(infra.NewTxManager(db))

	// 用户 1 试图删除属于用户 2 的购票人 21：SQL 的 user_id 条件使其命中 0 行
	mock.ExpectExec("UPDATE .ticket_user. SET .+ WHERE .*id = \\? AND user_id = \\?").
		WithArgs(sqlmock.AnyArg(), int64(21), int64(1), int64(0)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := repo.DeleteTicketUserById(context.Background(), 1, 21)
	if !errors.Is(err, errorx.ErrTicketUserNotFound) {
		t.Fatalf("跨用户删除应返回 ErrTicketUserNotFound，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}
