package coord

import (
	"context"
	"testing"
	"time"
)

type guardStep struct {
	name        string
	advance     time.Duration
	wantAcquire bool
	saveOrderNo int64 // 0 表示本步骤不写回订单号
	wantLoad    int64
}

// TestIdempotencyGuard 表驱动覆盖首次放行、窗口内重复与失败后重试
func TestIdempotencyGuard(t *testing.T) {
	const ttl = 3 * time.Second
	for _, tt := range []struct {
		name  string
		steps []guardStep
	}{
		{
			name: "首次放行并写回订单号",
			steps: []guardStep{
				{name: "首次", wantAcquire: true, saveOrderNo: 1001, wantLoad: 1001},
			},
		},
		{
			name: "窗口内重复请求读取同一订单号",
			steps: []guardStep{
				{name: "首次", wantAcquire: true, saveOrderNo: 1001, wantLoad: 1001},
				{name: "重复", wantAcquire: false, wantLoad: 1001},
			},
		},
		{
			name: "业务失败不写结果且过期后重试",
			steps: []guardStep{
				{name: "首次失败", wantAcquire: true},
				{name: "过期重试", advance: ttl + time.Second, wantAcquire: true, saveOrderNo: 1002, wantLoad: 1002},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rdb, mr := newTestRedis(t)
			guard := NewIdempotencyGuard(rdb)
			ctx := context.Background()
			const key = "idem:create:12:abc"

			for _, step := range tt.steps {
				t.Run(step.name, func(t *testing.T) {
					if step.advance > 0 {
						mr.FastForward(step.advance)
					}
					got, err := guard.Acquire(ctx, key, ttl)
					if err != nil || got != step.wantAcquire {
						t.Fatalf("放行判定 = %v，期望 %v，err=%v", got, step.wantAcquire, err)
					}
					if step.saveOrderNo != 0 {
						if err := guard.Save(ctx, key, step.saveOrderNo, ttl); err != nil {
							t.Fatalf("写回订单号失败: %v", err)
						}
					}
					if got, err := guard.Load(ctx, key); err != nil || got != step.wantLoad {
						t.Errorf("回读订单号 = %d，期望 %d，err=%v", got, step.wantLoad, err)
					}
				})
			}
		})
	}
}
