// Package config 定义 order 服务的运行时配置
package config

import (
	"fmt"
	"slices"
	"time"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
)

// Config order 服务的运行时配置
type Config struct {
	pkgconfig.BaseConfig
	Order OrderConf `json:",optional"`
}

// OrderConf 订单专属配置块
type OrderConf struct {
	Strategy         string        `json:",default=v3_local"` // 下单策略
	PayTimeout       time.Duration `json:",default=15m"`      // 支付超时，也是延迟取消到期时间
	IdempotentTTL    time.Duration `json:",default=3s"`       // 下单幂等窗口
	LockTTL          time.Duration `json:",default=3s"`       // 订单号维度锁 TTL
	GuardGracePeriod time.Duration `json:",default=5m"`       // 锁座守卫宽限期：守卫到期后中继才介入释放
	Outbox           OutboxConf    // outbox 中继配置
}

// OutboxConf outbox 中继配置，全部有默认封顶
type OutboxConf struct {
	Enabled     bool          `json:",default=true"` // 中继开关，关闭后消息只落库不投递
	Interval    time.Duration `json:",default=1s"`   // 扫描间隔
	BatchSize   int           `json:",default=100"`  // 单轮扫描上限
	Lease       time.Duration `json:",default=30s"`  // 已分发状态租约
	MaxRetry    int8          `json:",default=10"`   // 重试次数上限
	BackoffBase time.Duration `json:",default=1s"`   // 退避基数
	BackoffMax  time.Duration `json:",default=1m"`   // 退避上限
}

// Validate 校验订单配置，非法策略或非正时长直接拒绝启动
func (c OrderConf) Validate() error {
	if !slices.Contains(logic.StrategyNames, c.Strategy) {
		return fmt.Errorf("下单策略 %q 非法，可选值：%v", c.Strategy, logic.StrategyNames)
	}
	if c.PayTimeout <= 0 || c.IdempotentTTL <= 0 || c.LockTTL <= 0 {
		return fmt.Errorf("支付超时、幂等窗口与锁 TTL 必须为正数")
	}
	if !c.Outbox.Enabled {
		return nil
	}
	if c.Outbox.Interval <= 0 || c.Outbox.BatchSize <= 0 || c.Outbox.Lease <= 0 ||
		c.Outbox.MaxRetry <= 0 || c.Outbox.BackoffBase <= 0 ||
		c.Outbox.BackoffMax < c.Outbox.BackoffBase {
		return fmt.Errorf("outbox 配置非法: interval=%s batch=%d lease=%s maxRetry=%d backoff=%s~%s",
			c.Outbox.Interval, c.Outbox.BatchSize, c.Outbox.Lease,
			c.Outbox.MaxRetry, c.Outbox.BackoffBase, c.Outbox.BackoffMax)
	}
	return nil
}

// RelayOptions 把配置映射为中继装配参数
func (c OutboxConf) RelayOptions() outbox.RelayOptions {
	return outbox.RelayOptions{
		Interval:    c.Interval,
		BatchSize:   c.BatchSize,
		Lease:       c.Lease,
		MaxRetry:    c.MaxRetry,
		BackoffBase: c.BackoffBase,
		BackoffMax:  c.BackoffMax,
	}
}
