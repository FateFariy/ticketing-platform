package storage

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestStore(t *testing.T) (*SeatRemainStoreImpl, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewSeatRemainStore(rdb), mr
}

// TestRemain_Hit 验证 Hash 字段存在时返回整数余量
func TestRemain_Hit(t *testing.T) {
	store, mr := newTestStore(t)
	mr.HSet(seatKeys{ProgramId: 1001}.Remain(), "3001", "7")

	got, err := store.Remain(context.Background(), 1001, 3001)
	if err != nil || got != 7 {
		t.Fatalf("期望 7，实际 %d, %v", got, err)
	}
}

// TestRemain_Missing 验证 Hash 或字段缺失返回 -1
func TestRemain_Missing(t *testing.T) {
	store, mr := newTestStore(t)
	mr.HSet(seatKeys{ProgramId: 1001}.Remain(), "3001", "7")

	tests := []struct {
		name             string
		programId        int64
		ticketCategoryId int64
	}{
		{name: "Hash 不存在", programId: 1002, ticketCategoryId: 3001},
		{name: "字段缺失", programId: 1001, ticketCategoryId: 3009},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Remain(context.Background(), tt.programId, tt.ticketCategoryId)
			if err != nil || got != remainUninitialized {
				t.Fatalf("期望 -1，实际 %d, %v", got, err)
			}
		})
	}
}

// TestRemainBatch_WithMissing 验证批量读取混合命中与字段缺失
func TestRemainBatch_WithMissing(t *testing.T) {
	store, mr := newTestStore(t)
	mr.HSet(seatKeys{ProgramId: 1001}.Remain(), "3001", "3")
	mr.HSet(seatKeys{ProgramId: 1001}.Remain(), "3003", "0")

	got, err := store.RemainBatch(context.Background(), 1001, []int64{3001, 3002, 3003})
	if err != nil {
		t.Fatalf("批量读取失败: %v", err)
	}
	if got[3001] != 3 || got[3002] != remainUninitialized || got[3003] != 0 || len(got) != 3 {
		t.Fatalf("批量结果不符合预期: %+v", got)
	}
}

// TestRemainBatch_KeyMissing 验证整个 Hash 缺失时全部字段返回 -1
func TestRemainBatch_KeyMissing(t *testing.T) {
	store, _ := newTestStore(t)

	got, err := store.RemainBatch(context.Background(), 1002, []int64{3001, 3002})
	if err != nil {
		t.Fatalf("批量读取失败: %v", err)
	}
	if got[3001] != remainUninitialized || got[3002] != remainUninitialized || len(got) != 2 {
		t.Fatalf("批量结果不符合预期: %+v", got)
	}
}

// TestRemainBatch_Empty 验证空入参返回空映射且不发命令
func TestRemainBatch_Empty(t *testing.T) {
	store, mr := newTestStore(t)

	got, err := store.RemainBatch(context.Background(), 1001, nil)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("空入参应返回非 nil 空映射，实际 %+v, %v", got, err)
	}
	if len(mr.Keys()) != 0 {
		t.Fatalf("空入参不应产生任何 Redis 键: %v", mr.Keys())
	}
}
