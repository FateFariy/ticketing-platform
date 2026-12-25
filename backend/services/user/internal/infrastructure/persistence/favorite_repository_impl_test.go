package persistence

import (
	"context"
	"database/sql/driver"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
)

func TestInsertFavorite_DuplicateKey(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{
			name: "MySQL 1062",
			err:  &gomysql.MySQLError{Number: 1062, Message: "Duplicate entry '1001-2001' for key 'PRIMARY'"},
		},
		{name: "gorm.ErrDuplicatedKey", err: gorm.ErrDuplicatedKey},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := newTestDB(t)
			repo := NewFavoriteRepository(infra.NewTxManager(db))

			mock.ExpectExec("INSERT INTO .favorite. ").WillReturnError(c.err)

			if err := repo.InsertFavorite(context.Background(), &entity.Favorite{UserId: 1001, ProgramId: 2001}); err != nil {
				t.Fatalf("唯一键冲突应视为成功，实际: %v", err)
			}
			// 冲突后不得再发起 UPDATE 等列改写；ExpectationsWereMet 同时确认没有额外 SQL
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("未满足的 SQL 期望: %v", err)
			}
		})
	}
}

func TestDeleteFavorite_ZeroRows(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewFavoriteRepository(infra.NewTxManager(db))

	mock.ExpectExec("DELETE FROM .favorite. WHERE user_id = \\? AND program_id = \\?").
		WithArgs(int64(1001), int64(2001)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := repo.DeleteFavorite(context.Background(), &entity.Favorite{UserId: 1001, ProgramId: 2001}); err != nil {
		t.Fatalf("影响 0 行应视为成功，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestListFavoriteByUserId_FirstPage 断言第一页的排序与 LIMIT 参数
func TestListFavoriteByUserId_FirstPage(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewFavoriteRepository(infra.NewTxManager(db))

	rows := sqlmock.NewRows([]string{"user_id", "program_id"}).
		AddRow(int64(1001), int64(2003)).
		AddRow(int64(1001), int64(2002)).
		AddRow(int64(1001), int64(2001))
	mock.ExpectQuery("SELECT .+ FROM .favorite. WHERE user_id = \\? ORDER BY created_at DESC, program_id DESC LIMIT \\?").
		WithArgs(int64(1001), 20).
		WillReturnRows(rows)

	list, err := repo.ListFavoriteByUserId(context.Background(), 1001, 1, 20)
	if err != nil {
		t.Fatalf("查询收藏清单失败: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("返回条数 = %d, 期望 3", len(list))
	}
	for i, want := range []int64{2003, 2002, 2001} {
		if list[i].UserId != 1001 || list[i].ProgramId != want {
			t.Fatalf("第 %d 条映射错误: %+v", i, list[i])
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestListFavoriteByUserId_SecondPage 断言第二页按 20 条偏移 20 条
func TestListFavoriteByUserId_SecondPage(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewFavoriteRepository(infra.NewTxManager(db))

	mock.ExpectQuery("SELECT .+ FROM .favorite. WHERE user_id = \\? ORDER BY created_at DESC, program_id DESC LIMIT \\? OFFSET \\?").
		WithArgs(int64(1001), 20, 20).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "program_id"}).
			AddRow(int64(1001), int64(2001)))

	list, err := repo.ListFavoriteByUserId(context.Background(), 1001, 2, 20)
	if err != nil {
		t.Fatalf("查询第二页失败: %v", err)
	}
	if len(list) != 1 || list[0].ProgramId != 2001 {
		t.Fatalf("第二页结果错误: %+v", list)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestListFavoriteByUserId_PaginationNormalized 断言分页边界收敛：零值取默认 20、超上限截断 50
func TestListFavoriteByUserId_PaginationNormalized(t *testing.T) {
	cases := []struct {
		name     string
		page     int
		pageSize int
		wantArgs []driver.Value
	}{
		{name: "pageSize 零值取默认 20", page: 1, pageSize: 0, wantArgs: []driver.Value{int64(1001), 20}},
		{name: "pageSize 超上限截断 50", page: 1, pageSize: 100, wantArgs: []driver.Value{int64(1001), 50}},
		{name: "page 零值取 1", page: 0, pageSize: 10, wantArgs: []driver.Value{int64(1001), 10}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := newTestDB(t)
			repo := NewFavoriteRepository(infra.NewTxManager(db))

			mock.ExpectQuery("SELECT .+ FROM .favorite. WHERE user_id = \\? ORDER BY created_at DESC, program_id DESC LIMIT \\?").
				WithArgs(c.wantArgs...).
				WillReturnRows(sqlmock.NewRows([]string{"user_id", "program_id"}))

			if _, err := repo.ListFavoriteByUserId(context.Background(), 1001, c.page, c.pageSize); err != nil {
				t.Fatalf("查询收藏清单失败: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("未满足的 SQL 期望: %v", err)
			}
		})
	}
}

// TestListFavoriteByUserId_Empty 断言空结果返回空集合且不报错
func TestListFavoriteByUserId_Empty(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewFavoriteRepository(infra.NewTxManager(db))

	mock.ExpectQuery("SELECT .+ FROM .favorite. WHERE user_id = \\? ORDER BY created_at DESC, program_id DESC LIMIT \\?").
		WithArgs(int64(1001), 20).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "program_id"}))

	list, err := repo.ListFavoriteByUserId(context.Background(), 1001, 1, 20)
	if err != nil {
		t.Fatalf("空结果不应报错: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("空结果条数 = %d, 期望 0", len(list))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestCountFavoriteByUserId 断言按用户统计收藏总数的 COUNT 语句与扫描结果
func TestCountFavoriteByUserId(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewFavoriteRepository(infra.NewTxManager(db))

	mock.ExpectQuery("SELECT count\\(\\*\\) FROM .favorite. WHERE user_id = \\?").
		WithArgs(int64(1001)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(7)))

	total, err := repo.CountFavorite(context.Background(), 1001)
	if err != nil {
		t.Fatalf("统计收藏数量失败: %v", err)
	}
	if total != 7 {
		t.Errorf("总数 = %d, 期望 7", total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

// TestCountFavoriteByUserAndProgram 断言按复合主键统计收藏关系的 SQL 与扫描结果
func TestCountFavoriteByUserAndProgram(t *testing.T) {
	cases := []struct {
		name  string
		count int64
		want  int64
	}{
		{name: "已收藏", count: 1, want: 1},
		{name: "未收藏", count: 0, want: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := newTestDB(t)
			repo := NewFavoriteRepository(infra.NewTxManager(db))

			mock.ExpectQuery("SELECT count\\(\\*\\) FROM .favorite. WHERE user_id = \\? AND program_id = \\?").
				WithArgs(int64(1001), int64(2001)).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(c.count))

			total, err := repo.CountFavoriteByUserAndProgram(context.Background(), 1001, 2001)
			if err != nil {
				t.Fatalf("统计收藏关系失败: %v", err)
			}
			if total != c.want {
				t.Errorf("总数 = %d, 期望 %d", total, c.want)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("未满足的 SQL 期望: %v", err)
			}
		})
	}
}
