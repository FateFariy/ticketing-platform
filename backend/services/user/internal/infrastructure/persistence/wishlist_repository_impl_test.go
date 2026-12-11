package persistence

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	gomysql "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
)

func TestInsertWishlist_DuplicateKey(t *testing.T) {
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
			repo := NewWishlistRepository(infra.NewTxManager(db))

			mock.ExpectExec("INSERT INTO .wishlist. ").WillReturnError(c.err)

			if err := repo.InsertWishlist(context.Background(), &entity.Wishlist{UserId: 1001, ProgramId: 2001}); err != nil {
				t.Fatalf("唯一键冲突应视为成功，实际: %v", err)
			}
			// 冲突后不得再发起 UPDATE 等列改写；ExpectationsWereMet 同时确认没有额外 SQL
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("未满足的 SQL 期望: %v", err)
			}
		})
	}
}

func TestDeleteWishlist_ZeroRows(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewWishlistRepository(infra.NewTxManager(db))

	mock.ExpectExec("DELETE FROM .wishlist. WHERE user_id = \\? AND program_id = \\?").
		WithArgs(int64(1001), int64(2001)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := repo.DeleteWishlist(context.Background(), &entity.Wishlist{UserId: 1001, ProgramId: 2001}); err != nil {
		t.Fatalf("影响 0 行应视为成功，实际: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("未满足的 SQL 期望: %v", err)
	}
}

func TestListWishlistByUserId_OrderedAndLimited(t *testing.T) {
	db, mock := newTestDB(t)
	repo := NewWishlistRepository(infra.NewTxManager(db))

	rows := sqlmock.NewRows([]string{"user_id", "program_id"}).
		AddRow(int64(1001), int64(2003)).
		AddRow(int64(1001), int64(2002)).
		AddRow(int64(1001), int64(2001))
	mock.ExpectQuery("SELECT .+ FROM .wishlist. WHERE user_id = \\? ORDER BY created_at DESC, program_id DESC LIMIT \\?").
		WithArgs(int64(1001), 50).
		WillReturnRows(rows)

	list, err := repo.ListWishlistByUserId(context.Background(), 1001, 50)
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

func TestListWishlistByUserId_LimitNormalized(t *testing.T) {
	cases := []struct {
		name  string
		limit int
		want  int
	}{
		{name: "零值取默认", limit: 0, want: 20},
		{name: "负值取默认", limit: -1, want: 20},
		{name: "区间内原样", limit: 10, want: 10},
		{name: "边界 50", limit: 50, want: 50},
		{name: "超上限截断", limit: 100, want: 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, mock := newTestDB(t)
			repo := NewWishlistRepository(infra.NewTxManager(db))

			mock.ExpectQuery("SELECT .+ FROM .wishlist. WHERE user_id = \\? ORDER BY created_at DESC, program_id DESC LIMIT \\?").
				WithArgs(int64(1001), c.want).
				WillReturnRows(sqlmock.NewRows([]string{"user_id", "program_id"}))

			if _, err := repo.ListWishlistByUserId(context.Background(), 1001, c.limit); err != nil {
				t.Fatalf("查询收藏清单失败: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("未满足的 SQL 期望: %v", err)
			}
		})
	}
}
