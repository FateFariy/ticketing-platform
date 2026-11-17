package logic

import (
	"context"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// TestNewCreateOrderStrategy 断言配置值映射到对应策略、默认策略与非法值报错
func TestNewCreateOrderStrategy(t *testing.T) {
	create := func(context.Context, *vo.OrderCommand) (*aggregate.OrderDetail, error) {
		return &aggregate.OrderDetail{}, nil
	}
	tests := []struct {
		name    string
		wantErr bool
	}{
		{name: StrategyV1Distributed},
		{name: StrategyV2TicketLock},
		{name: StrategyV3Local},
		{name: StrategyV4Async},
		{name: "v9_unknown", wantErr: true},
		{name: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			strategy, err := NewCreateOrderStrategy(tt.name, create, &fakeLock{}, 0)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewCreateOrderStrategy(%q) err=%v，期望报错 %v", tt.name, err, tt.wantErr)
			}
			if err == nil && strategy.Name() != tt.name {
				t.Errorf("策略名 = %q，期望 %q", strategy.Name(), tt.name)
			}
		})
	}
}

// TestStrategyV3LocalDefault 默认策略为 v3_local，且不依赖分布式锁
func TestStrategyV3LocalDefault(t *testing.T) {
	lock := &fakeLock{}
	create := func(context.Context, *vo.OrderCommand) (*aggregate.OrderDetail, error) {
		return &aggregate.OrderDetail{Order: &entity.Order{OrderNo: 1001}}, nil
	}
	strategy, err := NewCreateOrderStrategy(StrategyV3Local, create, lock, 0)
	if err != nil {
		t.Fatalf("构造默认策略失败: %v", err)
	}
	order, err := strategy.Create(context.Background(), &vo.OrderCommand{ProgramId: 34, TicketCategoryId: 56})
	if err != nil || order.Order.OrderNo != 1001 {
		t.Fatalf("默认策略执行失败 order=%+v err=%v", order, err)
	}
	if lock.tryCalls != 0 {
		t.Errorf("v3_local 不应获取分布式锁，实际 %d 次", lock.tryCalls)
	}
}
