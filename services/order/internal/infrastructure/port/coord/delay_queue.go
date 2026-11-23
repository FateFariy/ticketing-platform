package coord

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm/clause"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence/model"
)

// delayTaskKey 延迟任务 ZSet 键
const delayTaskKey = "order:delay:task"

// DelayQueueImpl 先落投递记录再写延迟 ZSet，重复 message_id 由唯一键幂等
type DelayQueueImpl struct {
	tx  *infra.TxManager
	rdb *redis.Client
	now func() time.Time
}

var (
	_ adapter.DelayQueue     = (*DelayQueueImpl)(nil)
	_ adapter.DelayTaskQueue = (*DelayQueueImpl)(nil)
)

// NewDelayQueue 构造延迟队列，now 由装配层注入以便确定性测试
func NewDelayQueue(tx *infra.TxManager, rdb *redis.Client, now func() time.Time) *DelayQueueImpl {
	return &DelayQueueImpl{tx: tx, rdb: rdb, now: now}
}

// Push 序列化 payload 后投递到本地消息表并写延迟 ZSet，重复 message_id 由唯一键幂等
func (q *DelayQueueImpl) Push(ctx context.Context, messageType enum.MsgType, messageId string, payload any, delay time.Duration) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化延迟消息 %s: %w", messageId, err)
	}
	message := &model.OutboxMessage{
		MessageId:   messageId,
		MessageType: messageType,
		Payload:     data,
		Status:      enum.MsgStatusPending,
	}
	if err := q.tx.DBWithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "message_id"}},
		DoNothing: true,
	}).Create(message).Error; err != nil {
		return fmt.Errorf("写入本地消息记录 %s: %w", messageId, err)
	}
	if err := q.rdb.ZAdd(ctx, delayTaskKey, redis.Z{
		Score:  float64(q.now().Add(delay).UnixMilli()),
		Member: messageId,
	}).Err(); err != nil {
		return fmt.Errorf("投递延迟任务 %s: %w", messageId, err)
	}
	return nil
}

// ListDue 读取已到期的任务成员，最多 limit 个，不移除任务
func (q *DelayQueueImpl) ListDue(ctx context.Context, now time.Time, limit int) ([]string, error) {
	members, err := q.rdb.ZRangeArgs(ctx, redis.ZRangeArgs{
		Key:     delayTaskKey,
		Start:   "-inf",
		Stop:    strconv.FormatInt(now.UnixMilli(), 10),
		ByScore: true,
		Count:   int64(limit),
	}).Result()
	if err != nil {
		return nil, fmt.Errorf("读取到期延迟任务: %w", err)
	}
	return members, nil
}

// Reschedule 把任务成员改期到 at 时刻
func (q *DelayQueueImpl) Reschedule(ctx context.Context, member string, at time.Time) error {
	if err := q.rdb.ZAdd(ctx, delayTaskKey, redis.Z{
		Score:  float64(at.UnixMilli()),
		Member: member,
	}).Err(); err != nil {
		return fmt.Errorf("改期延迟任务 %s: %w", member, err)
	}
	return nil
}

// Remove 从延迟队列移除任务成员，重复移除按幂等处理
func (q *DelayQueueImpl) Remove(ctx context.Context, member string) error {
	if err := q.rdb.ZRem(ctx, delayTaskKey, member).Err(); err != nil {
		return fmt.Errorf("移除延迟任务 %s: %w", member, err)
	}
	return nil
}
