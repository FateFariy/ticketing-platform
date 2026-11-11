package storage

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
)

const remainUninitialized int64 = -1 // Key 缺失表示库存未初始化

// SeatRemainStoreImpl 基于 Redis 的只读余量投影
type SeatRemainStoreImpl struct {
	rdb *redis.Client
}

var _ adapter.SeatRemainStore = (*SeatRemainStoreImpl)(nil)

// NewSeatRemainStore 构造余量存储
func NewSeatRemainStore(rdb *redis.Client) *SeatRemainStoreImpl {
	return &SeatRemainStoreImpl{rdb: rdb}
}

// Remain 读取单个票档余量；Key 缺失返回 -1
func (s *SeatRemainStoreImpl) Remain(ctx context.Context, programId, ticketCategoryId int64) (int64, error) {
	value, err := s.rdb.Get(ctx, SeatRemainKey(programId, ticketCategoryId)).Result()
	if errors.Is(err, redis.Nil) {
		return remainUninitialized, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取票档 %d 余量: %w", ticketCategoryId, err)
	}
	return parseRemain(ticketCategoryId, value)
}

// RemainBatch 用 Pipeline 批量读取余量；缺失项返回 -1，空入参不发命令
func (s *SeatRemainStoreImpl) RemainBatch(ctx context.Context, programId int64, ticketCategoryIds []int64) (map[int64]int64, error) {
	result := make(map[int64]int64, len(ticketCategoryIds))
	if len(ticketCategoryIds) == 0 {
		return result, nil
	}

	pipe := s.rdb.Pipeline()
	commands := make(map[int64]*redis.StringCmd, len(ticketCategoryIds))
	for _, id := range ticketCategoryIds {
		commands[id] = pipe.Get(ctx, SeatRemainKey(programId, id))
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("批量读取节目 %d 余量: %w", programId, err)
	}

	for id, cmd := range commands {
		value, err := cmd.Result()
		if errors.Is(err, redis.Nil) {
			result[id] = remainUninitialized
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("读取票档 %d 余量: %w", id, err)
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
func parseRemain(ticketCategoryId int64, value string) (int64, error) {
	remain, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("解析票档 %d 余量 %q: %w", ticketCategoryId, value, err)
	}
	return remain, nil
}
