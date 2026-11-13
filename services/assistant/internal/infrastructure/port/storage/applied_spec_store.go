package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// appliedSpecKeyPrefix 生效规格 Key 前缀，完整键名为 assistant:applied:{conversationId}
const appliedSpecKeyPrefix = "assistant:applied:"

// AppliedSpecStoreImpl 基于 Redis 的会话级生效规格缓存
type AppliedSpecStoreImpl struct {
	client *redis.Client
	ttl    time.Duration
}

var _ adapter.AppliedSpecStore = (*AppliedSpecStoreImpl)(nil)

// NewAppliedSpecStore 构造生效规格缓存
func NewAppliedSpecStore(client *redis.Client, ttl time.Duration) *AppliedSpecStoreImpl {
	if client == nil {
		panic("assistant: Redis 客户端不能为空")
	}
	return &AppliedSpecStoreImpl{client: client, ttl: ttl}
}

// Load 读取会话的生效规格，未命中或解析失败返回 nil
func (s *AppliedSpecStoreImpl) Load(ctx context.Context, conversationId string) *vo.AppliedSpec {
	key := appliedSpecKeyPrefix + conversationId
	raw, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			logx.Errorf("assistant: 读取生效规格 %s 失败: %v", key, err)
		}
		return nil
	}
	var spec vo.AppliedSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		logx.Errorf("assistant: 解析生效规格 %s 失败: %v", key, err)
		return nil
	}
	return &spec
}

// Save 写入会话的生效规格，失败只记日志不阻断检索
func (s *AppliedSpecStoreImpl) Save(ctx context.Context, conversationId string, spec *vo.AppliedSpec) {
	if spec == nil {
		return
	}
	key := appliedSpecKeyPrefix + conversationId
	raw, err := json.Marshal(spec)
	if err != nil {
		logx.Errorf("assistant: 序列化生效规格 %s 失败: %v", key, err)
		return
	}
	if err := s.client.Set(ctx, key, raw, s.ttl).Err(); err != nil {
		logx.Errorf("assistant: 写入生效规格 %s 失败: %v", key, err)
	}
}
