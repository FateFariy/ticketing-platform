package adapter

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// SeatRemainStore 票档实时余量只读端口；Key 未初始化返回 -1
type SeatRemainStore interface {
	// Remain 读取单个票档实时余量
	Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error)

	// RemainBatch 批量读取同一节目下多个票档的实时余量
	RemainBatch(ctx context.Context, programId int64, ticketCategoryIds []int64) (map[int64]int64, error)
}

// TagDictionary 目录标签字典端口
type TagDictionary interface {
	// ListTagValues 按维度返回目录去重取值：包含下架节目、排除已删除节目
	ListTagValues(ctx context.Context, dimension enum.TagDimension) ([]string, error)
}

// FavoriteClient 收藏状态只读端口：向 user 服务单点查询某用户是否已收藏某节目
type FavoriteClient interface {
	// IsFavorite 判断该用户是否已收藏该节目；下游不可用时返回 error，由详情链路降级处理
	IsFavorite(ctx context.Context, userId, programId int64) (bool, error)
}

// SeatInventoryStore 座位库存读写端口：初始化、锁定、释放与确认均在 Redis 内原子完成
type SeatInventoryStore interface {
	// InitProgram 初始化节目下各票档的可售座位池、余量与单价，已初始化的票档跳过
	InitProgram(ctx context.Context, in *vo.InitProgramInput) error

	// LockSeats 锁定指定座位或自动分配连续座位，失败时无任何库存变更
	LockSeats(ctx context.Context, in *vo.LockSeatsInput) (*vo.LockSeatsOutput, error)

	// ReleaseSeats 把锁定池座位迁移回可售池并回补余量，非锁定座位视为无操作
	ReleaseSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error)

	// ConfirmSeats 把锁定池座位迁移到已售池，不改变余量
	ConfirmSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error)

	// RefundSeats 退款回补：把已售池座位迁回可售池并回补余量，已售池不存在该座位视为幂等空操作
	RefundSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error)

	// GetLockResult 回查锁座结果三态，纯读且不改变库存
	GetLockResult(ctx context.Context, in *vo.GetLockResultInput) (*vo.GetLockResultOutput, error)
}
