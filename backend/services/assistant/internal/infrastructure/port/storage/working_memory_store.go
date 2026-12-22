package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// workingMemoryKeyPrefix 工作记忆 key 前缀，完整键名为 assistant:working-memory:{conversationId}
const workingMemoryKeyPrefix = "assistant:working-memory:"

// WorkingMemoryStoreImpl 基于 Redis 的会话级工作记忆缓存
type WorkingMemoryStoreImpl struct {
	client *redis.Client
	ttl    time.Duration
	maxIds int
}

var _ adapter.WorkingMemoryStore = (*WorkingMemoryStoreImpl)(nil)

// NewWorkingMemoryStore 构造工作记忆缓存；maxIds 非正表示不截断已检索节目 ID
func NewWorkingMemoryStore(client *redis.Client, ttl time.Duration, maxIds int) *WorkingMemoryStoreImpl {
	return &WorkingMemoryStoreImpl{client: client, ttl: ttl, maxIds: maxIds}
}

// Load 读取会话工作记忆：未命中返回 (nil, nil)，读取或解析失败返回 error 由调用方决定处理
func (s *WorkingMemoryStoreImpl) Load(ctx context.Context, conversationId string) (*vo.WorkingMemory, error) {
	key := workingMemoryKeyPrefix + conversationId
	raw, err := s.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		return nil, err
	}
	memory := &vo.WorkingMemory{}
	if err := json.Unmarshal(raw, memory); err != nil {
		return nil, err
	}
	return memory, nil
}

// Save 写入会话工作记忆：失败返回 error 由调用方决定处理；只截断 SearchedProgramIds
func (s *WorkingMemoryStoreImpl) Save(ctx context.Context, conversationId string, memory *vo.WorkingMemory) error {
	if memory == nil {
		return nil
	}
	stored := *memory
	if ids := utils.Distinct(memory.SearchedProgramIds); len(ids) > 0 {
		if s.maxIds > 0 && len(ids) > s.maxIds {
			ids = ids[len(ids)-s.maxIds:]
		}
		stored.SearchedProgramIds = ids
	}
	key := workingMemoryKeyPrefix + conversationId
	raw, err := json.Marshal(&stored)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, key, raw, s.ttl).Err()
}
