package storage

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// newSeatStoreTestRedis 启动进程内 Redis 并返回可用的库存实现
func newSeatStoreTestRedis(t *testing.T) (*SeatInventoryStoreImpl, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewSeatInventoryStore(rdb), rdb
}

// TestSeatInventoryKeys 验证 seatKeys 构造的 Key 格式
func TestSeatInventoryKeys(t *testing.T) {
	k := seatKeys{ProgramId: 1001, TicketCategoryId: 3001}
	if got := k.NoSold(); got != "program:seat:no_sold:1001:3001" {
		t.Fatalf("可售池 Key 不符合预期: %s", got)
	}
	if got := k.Lock(); got != "program:seat:lock:1001:3001" {
		t.Fatalf("锁定池 Key 不符合预期: %s", got)
	}
	if got := k.Sold(); got != "program:seat:sold:1001:3001" {
		t.Fatalf("已售池 Key 不符合预期: %s", got)
	}
	if got := k.Remain(); got != "program:ticket:remain:1001" {
		t.Fatalf("余量 Key 不符合预期: %s", got)
	}
	if got := k.Price(); got != "program:ticket:price:1001" {
		t.Fatalf("单价 Key 不符合预期: %s", got)
	}
	if got := k.OrderIndex("1"); got != "program:seat:order:1001:3001:1" {
		t.Fatalf("订单索引 Key 不符合预期: %s", got)
	}
	if got := k.Failed("1"); got != "program:seat:failed:1001:1" {
		t.Fatalf("失败标记 Key 不符合预期: %s", got)
	}
	if got := (seatKeys{ProgramId: 1001}).Failed("1"); got != "program:seat:failed:1001:1" {
		t.Fatalf("无票档构造失败标记 Key 不符合预期: %s", got)
	}
}

// TestSeatInventoryStore_Flow 验证初始化、锁座、释放、确认与余量口径
func TestSeatInventoryStore_Flow(t *testing.T) {
	ctx := context.Background()
	store, rdb := newSeatStoreTestRedis(t)
	price := common.RequireFromString("380.00")
	k := seatKeys{ProgramId: 1001, TicketCategoryId: 3001}

	seats := []*entity.Seat{
		{ID: 1, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 1},
		{ID: 2, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 2},
		{ID: 3, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 3},
	}
	if err := store.InitProgram(ctx, &vo.InitProgramInput{
		ProgramId: 1001,
		Categories: []*vo.InitCategoryInput{
			{TicketCategoryId: 3001, Total: 3, Price: price, Seats: seats},
		},
	}); err != nil {
		t.Fatalf("初始化库存失败: %v", err)
	}
	if got := rdb.HLen(ctx, k.NoSold()).Val(); got != 3 {
		t.Fatalf("可售池座位数应为 3，实际 %d", got)
	}
	if got := rdb.HGet(ctx, k.Remain(), "3001").Val(); got != "3" {
		t.Fatalf("初始化余量应为 3，实际 %s", got)
	}
	if got := rdb.HGet(ctx, k.Price(), "3001").Val(); got != "380.00" {
		t.Fatalf("初始化单价应为 380.00，实际 %s", got)
	}

	locked, err := store.LockSeats(ctx, &vo.LockSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, Type: 1,
		SeatIds: []int64{3, 1}, Count: 2, Price: price, Identifier: "1",
	})
	if err != nil {
		t.Fatalf("指定座位锁座失败: %v", err)
	}
	if len(locked.Seats) != 2 || locked.Seats[0].SeatId != 3 || locked.Seats[1].SeatId != 1 ||
		locked.Seats[0].TicketCategoryId != 3001 || !locked.Seats[0].Price.Equal(price) ||
		locked.BeforeRemain != 3 || locked.AfterRemain != 1 {
		t.Fatalf("指定座位锁座结果不符合预期: %+v", locked)
	}
	if got := rdb.HGet(ctx, k.Lock(), "1").Val(); got != "1:1:1" {
		t.Fatalf("锁定池占用者不符合预期: %s", got)
	}

	adjacent, err := store.LockSeats(ctx, &vo.LockSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, Type: 2,
		Count: 1, Price: price, Identifier: "2",
	})
	if err != nil {
		t.Fatalf("随机分配失败: %v", err)
	}
	if len(adjacent.Seats) != 1 || adjacent.Seats[0].SeatId != 2 || adjacent.AfterRemain != 0 {
		t.Fatalf("随机分配结果不符合预期: %+v", adjacent)
	}

	released, err := store.ReleaseSeats(ctx, &vo.OperateSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 1, SeatIds: []int64{1, 3},
	})
	if err != nil {
		t.Fatalf("释放座位失败: %v", err)
	}
	if released.BeforeRemain != 0 || released.AfterRemain != 2 {
		t.Fatalf("释放余量不符合预期: %+v", released)
	}

	confirmed, err := store.ConfirmSeats(ctx, &vo.OperateSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 2, SeatIds: []int64{2},
	})
	if err != nil {
		t.Fatalf("确认座位失败: %v", err)
	}
	if confirmed.BeforeRemain != 2 || confirmed.AfterRemain != 2 {
		t.Fatalf("确认不应改变余量: %+v", confirmed)
	}
	if got := rdb.HLen(ctx, k.Sold()).Val(); got != 1 {
		t.Fatalf("已售池座位数应为 1，实际 %d", got)
	}
	if got := rdb.HLen(ctx, k.NoSold()).Val(); got != 2 {
		t.Fatalf("可售池座位数应为 2，实际 %d", got)
	}
}

// TestSeatInventoryStore_InitMismatch 验证座位数与总票数不一致时拒绝初始化
func TestSeatInventoryStore_InitMismatch(t *testing.T) {
	ctx := context.Background()
	store, rdb := newSeatStoreTestRedis(t)
	err := store.InitProgram(ctx, &vo.InitProgramInput{
		ProgramId: 1001,
		Categories: []*vo.InitCategoryInput{
			{TicketCategoryId: 3001, Total: 5, Price: common.RequireFromString("380.00"), Seats: []*entity.Seat{
				{ID: 1, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 1},
			}},
		},
	})
	if common.AsBizError(err).Code != 3008 {
		t.Fatalf("应返回 3008 数据不一致，实际 %v", err)
	}
	k := seatKeys{ProgramId: 1001, TicketCategoryId: 3001}
	if got := rdb.Exists(ctx, k.NoSold()).Val(); got != 0 {
		t.Fatal("初始化失败时不应写入可售池")
	}
}

// TestSeatInventoryStore_GetLockResult 覆盖回查三态与座位明细
func TestSeatInventoryStore_GetLockResult(t *testing.T) {
	ctx := context.Background()
	store, rdb := newSeatStoreTestRedis(t)
	price := common.RequireFromString("380.00")
	in := &vo.GetLockResultInput{ProgramId: 1001, OrderNo: 7, TicketCategoryId: 3001}

	getState := func() *vo.GetLockResultOutput {
		t.Helper()
		out, err := store.GetLockResult(ctx, in)
		if err != nil {
			t.Fatalf("回查订单状态失败: %v", err)
		}
		return out
	}

	// 无任何标记时为未定态
	if state := getState().State; state != enum.LockResultStatePending {
		t.Fatalf("初始应为未定态，实际 %v", state)
	}

	// 业务校验失败（价格不符）写失败标记，回查得到失败态
	err := store.InitProgram(ctx, &vo.InitProgramInput{
		ProgramId: 1001,
		Categories: []*vo.InitCategoryInput{
			{TicketCategoryId: 3001, Total: 1, Price: price, Seats: []*entity.Seat{
				{ID: 1, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 1},
			}},
		},
	})
	if err != nil {
		t.Fatalf("初始化库存失败: %v", err)
	}
	if _, err = store.LockSeats(ctx, &vo.LockSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, Type: 2, Count: 1,
		Price: common.RequireFromString("999.00"), Identifier: "7",
	}); err == nil {
		t.Fatal("价格不符应锁座失败")
	}
	if state := getState().State; state != enum.LockResultStateFailed {
		t.Fatalf("锁座失败后应为失败态，实际 %v", state)
	}

	// 同订单重试成功：失败标记被清除，回查得到锁定态并携带座位
	if _, err = store.LockSeats(ctx, &vo.LockSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, Type: 2, Count: 1,
		Price: price, Identifier: "7",
	}); err != nil {
		t.Fatalf("重试锁座失败: %v", err)
	}
	locked := getState()
	if locked.State != enum.LockResultStateLocked || len(locked.Seats) != 1 {
		t.Fatalf("锁定态结果不符合预期: %+v", locked)
	}
	if seat := locked.Seats[0]; seat.SeatId != 1 || seat.RowNo != 1 || seat.ColNo != 1 ||
		seat.TicketCategoryId != 3001 || !seat.Price.Equal(price) {
		t.Fatalf("回查座位不符合预期: %+v", seat)
	}

	// 失败标记与索引并存时锁定优先
	if err = rdb.Set(ctx, (seatKeys{ProgramId: 1001}).Failed("7"), "1", 0).Err(); err != nil {
		t.Fatalf("预置失败标记失败: %v", err)
	}
	if state := getState().State; state != enum.LockResultStateLocked {
		t.Fatalf("索引与失败标记并存应锁定优先，实际 %v", state)
	}
	// 移除人为预置的失败标记，隔离释放后的未定态断言
	if err = rdb.Del(ctx, (seatKeys{ProgramId: 1001}).Failed("7")).Err(); err != nil {
		t.Fatalf("清理失败标记失败: %v", err)
	}

	// 释放后订单座位索引被清理，回查回到未定态
	if _, err = store.ReleaseSeats(ctx, &vo.OperateSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 7,
	}); err != nil {
		t.Fatalf("按订单释放失败: %v", err)
	}
	if state := getState().State; state != enum.LockResultStatePending {
		t.Fatalf("释放后应为未定态，实际 %v", state)
	}
}
