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

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
)

var lastSQL string

func newTestRepo(t *testing.T) (*TicketOrderRepositoryImpl, sqlmock.Sqlmock) {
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
	return NewTicketOrderRepository(infra.NewTxManager(db)), mock
}

func sampleOrder() *entity.Order {
	return &entity.Order{
		ID:               9001,
		OrderNo:          1001,
		UserId:           12,
		ProgramId:        34,
		TicketCategoryId: 56,
		TicketCount:      2,
		OrderStatus:      enum.OrderStatusNoPay,
		OrderPrice:       common.RequireFromString("19.90"),
		CreatedAt:        time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC),
		PayDeadline:      time.Date(2026, 11, 11, 10, 15, 0, 0, time.UTC),
	}
}

func orderRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "order_no", "user_id", "program_id", "program_ticket_category_id", "ticket_count",
		"order_price", "pay_channel", "order_status", "created_at", "pay_deadline", "updated_at", "deleted",
	}).AddRow(int64(9001), int64(1001), int64(12), int64(34), int64(56), int64(2),
		"19.90", "mock", int8(0), time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 11, 10, 15, 0, 0, time.UTC),
		time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC), int64(0))
}

// TestInsertOrderAndTickets 断言两张表的 INSERT 与事务边界
func TestInsertOrderAndTickets(t *testing.T) {
	repo, mock := newTestRepo(t)
	ctx := context.Background()

	mock.ExpectBegin()
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := repo.Do(ctx, func(txCtx context.Context) error {
		if err := repo.InsertOrder(txCtx, sampleOrder()); err != nil {
			return err
		}
		if !strings.Contains(lastSQL, "pay_deadline") {
			t.Errorf("订单 INSERT 缺少 pay_deadline: %s", lastSQL)
		}
		return repo.InsertOrderTickets(txCtx, []*entity.OrderTicket{{OrderNo: 1001, SeatId: 78}})
	})
	if err != nil {
		t.Fatalf("事务落库失败: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("sqlmock 期望未满足: %v", err)
	}
}

// TestSelectOrderByNo 覆盖命中与不存在返回 4001
func TestSelectOrderByNo(t *testing.T) {
	repo, mock := newTestRepo(t)
	ctx := context.Background()

	mock.ExpectQuery(".*").WillReturnRows(orderRows())
	got, err := repo.SelectOrderByNo(ctx, 1001)
	if err != nil {
		t.Fatalf("查询订单失败: %v", err)
	}
	if got.OrderNo != 1001 || got.UserId != 12 || !got.OrderPrice.Equal(common.RequireFromString("19.90")) {
		t.Errorf("订单映射错误: %+v", got)
	}
	if got.PayChannel != "mock" {
		t.Errorf("支付渠道 = %q，期望 mock", got.PayChannel)
	}
	if want := time.Date(2026, 11, 11, 10, 15, 0, 0, time.UTC); !got.PayDeadline.Equal(want) {
		t.Errorf("支付截止时间 = %v，期望 %v", got.PayDeadline, want)
	}
	if !strings.Contains(lastSQL, "order_no") || !strings.Contains(lastSQL, "pay_channel") {
		t.Errorf("主单查询 SQL 错误: %s", lastSQL)
	}

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if _, err = repo.SelectOrderByNo(ctx, 9999); !errors.Is(err, errorx.ErrOrderNotFound) {
		t.Errorf("不存在的订单应返回 4001，实际 %v", err)
	}
}

// TestListOrders 断言状态过滤、页码分页与创建时间倒序
func TestListOrders(t *testing.T) {
	repo, mock := newTestRepo(t)
	ctx := context.Background()

	// 状态过滤 + 页码分页：page=3, pageSize=20 → OFFSET 40
	mock.ExpectQuery(".*").WithArgs(12, 0, 0, 20, 40).WillReturnRows(orderRows())
	got, err := repo.ListOrders(ctx, 12, int32(enum.OrderStatusNoPay), 3, 20)
	if err != nil {
		t.Fatalf("列表查询失败: %v", err)
	}
	if len(got) != 1 || got[0].OrderNo != 1001 {
		t.Errorf("列表映射错误: %+v", got)
	}
	for _, part := range []string{"user_id", "order_status = ?", "LIMIT ? OFFSET ?", "created_at DESC"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("列表 SQL 缺少 %q: %s", part, lastSQL)
		}
	}

	// status=-1 不过滤状态：page=1, pageSize=20
	mock.ExpectQuery(".*").WithArgs(12, 0, 20).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if _, err := repo.ListOrders(ctx, 12, -1, 1, 20); err != nil {
		t.Fatalf("全部状态查询失败: %v", err)
	}
	if !strings.Contains(lastSQL, "LIMIT ?") || strings.Contains(lastSQL, "order_status =") {
		t.Errorf("不过滤状态 SQL 错误: %s", lastSQL)
	}
}

// TestCountOrders 断言状态过滤下的 COUNT 语句与总数扫描，status=-1 时不过滤状态
func TestCountOrders(t *testing.T) {
	repo, mock := newTestRepo(t)
	ctx := context.Background()

	mock.ExpectQuery(".*").WithArgs(12, 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(5)))
	total, err := repo.CountOrders(ctx, 12, int32(enum.OrderStatusNoPay))
	if err != nil {
		t.Fatalf("统计订单总数失败: %v", err)
	}
	if total != 5 {
		t.Errorf("总数 = %d，期望 5", total)
	}
	for _, part := range []string{"count(*)", "user_id", "order_status = ?"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("计数 SQL 缺少 %q: %s", part, lastSQL)
		}
	}

	mock.ExpectQuery(".*").WithArgs(12, 0).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(8)))
	total, err = repo.CountOrders(ctx, 12, -1)
	if err != nil {
		t.Fatalf("全部状态统计失败: %v", err)
	}
	if total != 8 {
		t.Errorf("全部状态总数 = %d，期望 8", total)
	}
	if strings.Contains(lastSQL, "order_status =") {
		t.Errorf("status=-1 不应过滤状态: %s", lastSQL)
	}
}

// TestListActiveTicketCounts 断言只查询未取消、未退款订单的订单号与票数
func TestListActiveTicketCounts(t *testing.T) {
	repo, mock := newTestRepo(t)
	mock.ExpectQuery(".*").WithArgs(12, 34, 0, 1, 0).
		WillReturnRows(sqlmock.NewRows([]string{"order_no", "ticket_count"}).
			AddRow(int64(5001), int64(2)).AddRow(int64(5002), int64(1)))
	entries, err := repo.ListActiveTicketCounts(context.Background(), 12, 34)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(entries) != 2 || entries[5001] != 2 || entries[5002] != 1 {
		t.Fatalf("查询结果不符: %+v", entries)
	}
	for _, part := range []string{"order_no", "ticket_count", "user_id", "program_id", "order_status IN (?,?)"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("查询 SQL 缺少 %q: %s", part, lastSQL)
		}
	}
}

// TestUpdateOrderStatus 断言条件更新只改 order_status 且带前置状态条件，返回受影响行数
func TestUpdateOrderStatus(t *testing.T) {
	repo, mock := newTestRepo(t)
	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))
	rows, err := repo.UpdateOrderStatus(context.Background(), 1001, enum.OrderStatusNoPay, enum.OrderStatusPayed)
	if err != nil {
		t.Fatalf("更新状态失败: %v", err)
	}
	if rows != 1 {
		t.Errorf("受影响行数 = %d，期望 1", rows)
	}
	if !strings.Contains(lastSQL, "order_no") || !strings.Contains(lastSQL, "order_status") {
		t.Errorf("条件更新 SQL 缺少定位或前置状态条件: %s", lastSQL)
	}

	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 0))
	rows, err = repo.UpdateOrderStatus(context.Background(), 1001, enum.OrderStatusNoPay, enum.OrderStatusPayed)
	if err != nil {
		t.Fatalf("条件未命中不应返回错误: %v", err)
	}
	if rows != 0 {
		t.Errorf("条件未命中受影响行数 = %d，期望 0", rows)
	}
}

// TestUpdateOrder 断言按订单号通用更新订单头，只写入实体中的非零字段，失败时错误向上抛出
func TestUpdateOrder(t *testing.T) {
	repo, mock := newTestRepo(t)

	mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateOrder(context.Background(), 1001, &entity.Order{PayChannel: "wechat"}); err != nil {
		t.Fatalf("更新订单失败: %v", err)
	}
	for _, part := range []string{"pay_channel", "order_no"} {
		if !strings.Contains(lastSQL, part) {
			t.Errorf("更新订单 SQL 缺少 %q: %s", part, lastSQL)
		}
	}

	wantErr := errors.New("更新失败")
	mock.ExpectExec(".*").WillReturnError(wantErr)
	if err := repo.UpdateOrder(context.Background(), 1001, &entity.Order{PayChannel: "alipay"}); !errors.Is(err, wantErr) {
		t.Errorf("更新订单错误未向上抛出，实际 %v", err)
	}
}
