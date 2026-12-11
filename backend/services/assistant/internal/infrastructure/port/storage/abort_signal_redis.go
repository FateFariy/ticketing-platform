package storage

import (
	"context"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// abortChannelPrefix 中止信号频道前缀，完整频道名为 assistant:abort:{runId}
const abortChannelPrefix = "assistant:abort:"

// RedisAbortSignal 基于 Redis pub/sub 的跨实例中止信号
type RedisAbortSignal struct {
	client *redis.Client
}

var _ adapter.AbortSignal = (*RedisAbortSignal)(nil)

// NewRedisAbortSignal 构造中止信号
func NewRedisAbortSignal(client *redis.Client) *RedisAbortSignal {
	return &RedisAbortSignal{client: client}
}

// Publish 向 assistant:abort:{runId} 频道发布 runId
func (s *RedisAbortSignal) Publish(ctx context.Context, runId string) error {
	if err := s.client.Publish(ctx, abortChannelPrefix+runId, runId).Err(); err != nil {
		return fmt.Errorf("发布中止信号 %s: %w", runId, err)
	}
	return nil
}

// Subscribe 以单次 PSubscribe assistant:abort:* 订阅并异步分发 runId；返回前确认订阅已建立
func (s *RedisAbortSignal) Subscribe(ctx context.Context, onAbort func(runId string)) error {
	pubsub := s.client.PSubscribe(ctx, abortChannelPrefix+"*")
	// 同步接收订阅确认，避免调用方在订阅就绪前发布信号导致丢失
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return fmt.Errorf("订阅中止信号: %w", err)
	}
	go func() {
		defer func() { _ = pubsub.Close() }()
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				runId := msg.Payload
				// 空 payload 时按频道名后缀还原 runId
				if runId == "" {
					runId = strings.TrimPrefix(msg.Channel, abortChannelPrefix)
				}
				onAbort(runId)
			}
		}
	}()
	return nil
}
