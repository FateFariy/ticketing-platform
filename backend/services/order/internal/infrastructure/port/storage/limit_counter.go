package storage

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

// 限购累加脚本：limit>0 时按成员写入 SET，SCARD 超限则回滚本次成员
// KEYS[1]=计数键 ARGV[1]=limit ARGV[2..]=本次成员；返回 1 通过，0 超出限额
const tryReserveLua = `
local limit = tonumber(ARGV[1])
if limit <= 0 then
  return 1
end
local members = {}
for i, v in ipairs(ARGV) do
  if i > 1 then
    members[i - 1] = v
  end
end
if #members == 0 then
  return 1
end
redis.call('SADD', KEYS[1], unpack(members))
if redis.call('SCARD', KEYS[1]) > limit then
  redis.call('SREM', KEYS[1], unpack(members))
  return 0
end
return 1
`

// 限购扣减脚本：按订单号与票数移除成员，重复执行无副作用
// KEYS[1]=计数键 ARGV[1..]=待移除成员；返回实际移除数
const releaseReserveLua = `
local members = {}
for i, v in ipairs(ARGV) do
  members[i] = v
end
if #members == 0 then
  return 0
end
return redis.call('SREM', KEYS[1], unpack(members))
`

// 限购重建脚本：单次调用内替换目标键的全部成员
// KEYS[1]=计数键 ARGV[1..]=重建成员
const rebuildReserveLua = `
local members = {}
for i, v in ipairs(ARGV) do
  members[i] = v
end
redis.call('DEL', KEYS[1])
if #members > 0 then
  redis.call('SADD', KEYS[1], unpack(members))
end
return 1
`

var (
	tryReserveScript     = redis.NewScript(tryReserveLua)
	releaseReserveScript = redis.NewScript(releaseReserveLua)
	rebuildReserveScript = redis.NewScript(rebuildReserveLua)
)

// LimitCounterImpl 基于 Redis SET 的限购计数实现
type LimitCounterImpl struct {
	rdb *redis.Client
}

var _ adapter.LimitCounter = (*LimitCounterImpl)(nil)

// NewLimitCounter 构造限购计数
func NewLimitCounter(rdb *redis.Client) *LimitCounterImpl {
	return &LimitCounterImpl{rdb: rdb}
}

// limitCounterKey 生成用户节目维度的计数键
func limitCounterKey(userId, programId int64) string {
	return fmt.Sprintf("order:limit:%d:%d", userId, programId)
}

// 生成订单占用的成员集合，seq 从 0 到 count-1
func limitMembers(orderNo, count int64) []any {
	members := make([]any, 0, count)
	for seq := int64(0); seq < count; seq++ {
		members = append(members, strconv.FormatInt(orderNo, 10)+":"+strconv.FormatInt(seq, 10))
	}
	return members
}

// TryReserve 在阈值内累加本次票数，超限回滚同一批成员
func (s *LimitCounterImpl) TryReserve(ctx context.Context, userId, programId, orderNo, count, limit int64) (bool, error) {
	if limit <= 0 || count <= 0 {
		return true, nil
	}
	key := limitCounterKey(userId, programId)
	args := append([]any{limit}, limitMembers(orderNo, count)...)
	result, err := tryReserveScript.Run(ctx, s.rdb, []string{key}, args...).Int64()
	if err != nil {
		return false, fmt.Errorf("累加限购计数 %s: %w", key, err)
	}
	return result == 1, nil
}

// Release 按订单号与票数移除成员
func (s *LimitCounterImpl) Release(ctx context.Context, userId, programId, orderNo, count int64) error {
	if count <= 0 {
		return nil
	}
	key := limitCounterKey(userId, programId)
	args := limitMembers(orderNo, count)
	if err := releaseReserveScript.Run(ctx, s.rdb, []string{key}, args...).Err(); err != nil {
		return fmt.Errorf("扣减订单 %d 限购计数 %s: %w", orderNo, key, err)
	}
	return nil
}

// Rebuild 以给定订单票数替换计数键的全部成员
func (s *LimitCounterImpl) Rebuild(ctx context.Context, userId, programId int64, counts map[int64]int64) error {
	key := limitCounterKey(userId, programId)
	args := make([]any, 0, len(counts)*6)
	for orderNo, count := range counts {
		args = append(args, limitMembers(orderNo, count)...)
	}
	if err := rebuildReserveScript.Run(ctx, s.rdb, []string{key}, args...).Err(); err != nil {
		return fmt.Errorf("重建限购计数 %s: %w", key, err)
	}
	return nil
}
