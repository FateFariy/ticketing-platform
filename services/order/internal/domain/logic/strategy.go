package logic

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// CreateOrderFunc 创建订单的同步执行函数，供策略包装
type CreateOrderFunc func(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error)

// CreateOrderStrategy 下单策略接口
type CreateOrderStrategy interface {
	// Name 返回策略名称
	Name() string

	// Create 按策略加锁后执行同步创建 Saga
	Create(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error)
}

// 下单策略名称，配置校验与装配共用同一份清单
const (
	StrategyV1Distributed = "v1_distributed" // 分布式锁削峰
	StrategyV2TicketLock  = "v2_ticket_lock" // 票档锁削峰
	StrategyV3Local       = "v3_local"       // 本地锁削峰
	StrategyV4Async       = "v4_async"       // 本地锁加异步等待
)

// StrategyNames 全部合法策略名称
var StrategyNames = []string{StrategyV1Distributed, StrategyV2TicketLock, StrategyV3Local, StrategyV4Async}

type strategyResult struct {
	order *aggregate.OrderDetail
	err   error
}

// createStrategy 各策略共用：本地锁削峰，按配置追加分布式锁或异步等待
type createStrategy struct {
	name        string
	create      CreateOrderFunc
	lock        adapter.OrderLocker
	lockTTL     time.Duration
	distributed bool
	async       bool
	mutexes     sync.Map
}

var _ CreateOrderStrategy = (*createStrategy)(nil)

// NewCreateOrderStrategy 按名称选择策略，非法名称直接报错阻止启动
func NewCreateOrderStrategy(name string, create CreateOrderFunc, lock adapter.OrderLocker, ttl time.Duration) (CreateOrderStrategy, error) {
	if create == nil || lock == nil {
		return nil, fmt.Errorf("order: 创建订单策略依赖不能为空")
	}
	s := &createStrategy{name: name, create: create, lock: lock, lockTTL: ttl}
	switch name {
	case StrategyV1Distributed:
		s.distributed = true
	case StrategyV2TicketLock:
		s.distributed = true // 单票档场景按 ID 排序后等价于固定顺序的双锁
	case StrategyV3Local:
	case StrategyV4Async:
		s.async = true
	default:
		return nil, fmt.Errorf("下单策略 %q 非法，可选值：%v", name, StrategyNames)
	}
	return s, nil
}

// Name 返回策略名称
func (s *createStrategy) Name() string { return s.name }

// Create 按策略加锁后执行同步创建 Saga
func (s *createStrategy) Create(ctx context.Context, cmd *vo.OrderCommand) (*aggregate.OrderDetail, error) {
	value, _ := s.mutexes.LoadOrStore(fmt.Sprintf("%d:%d", cmd.ProgramId, cmd.TicketCategoryId), &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	if s.distributed {
		key := fmt.Sprintf("lock:create:%d", cmd.ProgramId)
		lock, ok, err := s.lock.TryLock(ctx, key, s.lockTTL)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, common.ErrConcurrent
		}
		defer func() {
			if err := lock.Unlock(ctx); err != nil {
				logx.WithContext(ctx).Errorf("释放下单锁 %s 失败: %v", key, err)
			}
		}()
	}

	if s.async {
		ch := make(chan strategyResult, 1)
		go func() {
			order, err := s.create(ctx, cmd)
			ch <- strategyResult{order: order, err: err}
		}()
		result := <-ch
		return result.order, result.err
	}
	return s.create(ctx, cmd)
}
