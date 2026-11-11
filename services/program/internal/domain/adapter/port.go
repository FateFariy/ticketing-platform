package adapter

import "context"

// SeatRemainStore 票档实时余量只读端口；Key 未初始化返回 -1
type SeatRemainStore interface {
	// Remain 读取单个票档实时余量
	Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error)

	// RemainBatch 批量读取同一节目下多个票档的实时余量
	RemainBatch(ctx context.Context, programId int64, ticketCategoryIds []int64) (map[int64]int64, error)
}
