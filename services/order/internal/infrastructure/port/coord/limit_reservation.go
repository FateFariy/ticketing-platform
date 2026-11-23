package coord

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
)

// 限购预占脚本：limit>0 时校验 current+count 是否超过 limit-bought，通过则累加并刷新 TTL
// KEYS[1]=预占计数键 ARGV[1]=bought ARGV[2]=limit ARGV[3]=count ARGV[4]=ttl(秒)
// 返回 1 表示预占成功，0 表示超出限额
const tryReserveLua = `
local bought = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
local count = tonumber(ARGV[3])
local ttl = tonumber(ARGV[4])

if limit <= 0 then
  return 1
end

local current = tonumber(redis.call('GET', KEYS[1]) or '0')
if current + count > limit - bought then
  return 0
end

redis.call('INCRBY', KEYS[1], count)
redis.call('EXPIRE', KEYS[1], ttl)
return 1
`

// 限购回退脚本：GET 当前值，按 count 递减且不低于零，减到零时删除键
// KEYS[1]=预占计数键 ARGV[1]=count
// 返回 1 表示键存在并执行回退，0 表示键不存在
const releaseReserveLua = `
local count = tonumber(ARGV[1])
local current = redis.call('GET', KEYS[1])
if not current then
  return 0
end

local nextValue = math.max(0, tonumber(current) - count)
if nextValue == 0 then
  redis.call('DEL', KEYS[1])
else
  redis.call('SET', KEYS[1], nextValue)
end
return 1
`

var (
	tryReserveScript     = redis.NewScript(tryReserveLua)
	releaseReserveScript = redis.NewScript(releaseReserveLua)
)

// LimitReservationImpl 基于 Redis 的限购预占实现
type LimitReservationImpl struct {
	rdb *redis.Client
}

var _ adapter.LimitReservation = (*LimitReservationImpl)(nil)

// NewLimitReservation 构造限购预占
func NewLimitReservation(rdb *redis.Client) *LimitReservationImpl {
	return &LimitReservationImpl{rdb: rdb}
}

// limitReserveKey 生成 userId + programId 维度的预占键
func limitReserveKey(userId, programId int64) string {
	return fmt.Sprintf("order:limit_reserve:%d:%d", userId, programId)
}

// TryReserve 尝试预占限购额度，limit<=0 时不限购且不写 Redis
func (s *LimitReservationImpl) TryReserve(ctx context.Context, userId, programId, bought, limit, count int64, ttl time.Duration) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	key := limitReserveKey(userId, programId)
	result, err := tryReserveScript.Run(ctx, s.rdb, []string{key}, bought, limit, count, int64(ttl/time.Second)).Int64()
	if err != nil {
		return false, fmt.Errorf("预占限购额度 %s: %w", key, err)
	}
	return result == 1, nil
}

// Release 回退预占额度，按 count 递减且计数不低于零
func (s *LimitReservationImpl) Release(ctx context.Context, userId, programId, count int64) error {
	key := limitReserveKey(userId, programId)
	if err := releaseReserveScript.Run(ctx, s.rdb, []string{key}, count).Err(); err != nil {
		return fmt.Errorf("回退限购预占 %s: %w", key, err)
	}
	return nil
}

// canReserve 判定当前预占数加上本次数量后是否仍不超过可购额度，与 Lua 判定逻辑等价
func canReserve(current, bought, limit, count int64) bool {
	if limit <= 0 {
		return true
	}
	return current+count <= limit-bought
}

// releaseValue 计算回退后的预占计数，保证不低于零，与 Lua 回退逻辑等价
func releaseValue(current, count int64) int64 {
	if current <= count {
		return 0
	}
	return current - count
}
