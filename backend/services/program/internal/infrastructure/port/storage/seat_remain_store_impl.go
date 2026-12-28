package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
)

const remainUninitialized int64 = -1 // 字段缺失表示库存未初始化

// SeatRemainStoreImpl 基于 Redis 的只读余量投影
type SeatRemainStoreImpl struct {
	rdb *redis.Client
}

var _ adapter.SeatRemainStore = (*SeatRemainStoreImpl)(nil)

// NewSeatRemainStore 构造余量存储
func NewSeatRemainStore(rdb *redis.Client) *SeatRemainStoreImpl {
	return &SeatRemainStoreImpl{rdb: rdb}
}

// Remain 读取单个票档余量；字段缺失返回 -1
func (s *SeatRemainStoreImpl) Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error) {
	value, err := s.rdb.HGet(ctx, seatKeys{ProgramId: programId}.Remain(), utils.ToString(ticketCategoryId)).Result()
	if errors.Is(err, redis.Nil) {
		return remainUninitialized, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取票档 %d 余量: %w", ticketCategoryId, err)
	}
	return parseRemain(ticketCategoryId, value)
}

// RemainBatch 用 HMGet 批量读取节目余量；字段缺失返回 -1，空入参不发命令
func (s *SeatRemainStoreImpl) RemainBatch(ctx context.Context, programId int64, ticketCategoryIds []int64) (map[int64]int64, error) {
	result := make(map[int64]int64, len(ticketCategoryIds))
	if len(ticketCategoryIds) == 0 {
		return result, nil
	}

	fields := utils.Map(ticketCategoryIds, utils.ToString)
	values, err := s.rdb.HMGet(ctx, seatKeys{ProgramId: programId}.Remain(), fields...).Result()
	if err != nil {
		return nil, fmt.Errorf("批量读取节目 %d 余量: %w", programId, err)
	}

	for i, value := range values {
		id := ticketCategoryIds[i]
		if value == nil {
			result[id] = remainUninitialized
			continue
		}
		remain, err := parseRemain(id, value)
		if err != nil {
			return nil, err
		}
		result[id] = remain
	}
	return result, nil
}

// parseRemain 把 Redis 中的整数字符串解析为余量
func parseRemain(ticketCategoryId int64, value any) (int64, error) {
	remain, err := utils.MustConvert[int64](value)
	if err != nil {
		return 0, fmt.Errorf("解析票档 %d 余量 %q: %w", ticketCategoryId, value, err)
	}
	return remain, nil
}
