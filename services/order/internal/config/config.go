// Package config 定义 order 服务的运行时配置
package config

import (
	"fmt"
	"time"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
)

const (
	maxProgramLimitCacheTTL = time.Hour       // 节目限购阈值缓存过期时间上限
	minGateDelay            = 5 * time.Second // 就绪闸门延迟下限，作为锁座耗时上界的启动期近似
)

// Config order 服务的运行时配置
type Config struct {
	pkgconfig.BaseConfig
	PayTimeout        time.Duration         `json:",default=15m"` // 支付超时，也是延迟取消到期时间
	IdempotentTTL     time.Duration         `json:",default=3s"`  // 下单幂等窗口
	GateDelay         time.Duration         `json:",default=30s"` // 创建消息就绪闸门延迟，须大于锁座耗时上界
	LimitReserveTTL   time.Duration         `json:",default=10m"` // 限购预占 TTL，须覆盖 gateDelay 与落库重试窗口
	ProgramLimitCache ProgramLimitCacheConf // 节目限购阈值缓存配置
	Outbox            OutboxConf            // outbox 中继配置
	DelayCancel       DelayCancelConf       // 延迟关单消费者配置
}

// Validate 聚合订单服务专属配置校验
func (c Config) Validate() error {
	if c.PayTimeout <= 0 || c.IdempotentTTL <= 0 {
		return fmt.Errorf("支付超时与幂等窗口必须为正数")
	}
	if c.GateDelay <= 0 || c.LimitReserveTTL <= 0 {
		return fmt.Errorf("就绪闸门延迟与限购预占 TTL 必须为正数")
	}
	if c.GateDelay < minGateDelay {
		return fmt.Errorf("order 配置非法: GateDelay 不得小于 %s，实际 %s", minGateDelay, c.GateDelay)
	}
	if c.LimitReserveTTL <= c.GateDelay {
		return fmt.Errorf("order 配置非法: LimitReserveTTL 必须大于 GateDelay，实际 ttl=%s gateDelay=%s",
			c.LimitReserveTTL, c.GateDelay)
	}
	if err := c.ProgramLimitCache.validate(); err != nil {
		return err
	}
	if err := c.Outbox.validate(); err != nil {
		return err
	}
	return c.DelayCancel.validate()
}

// ProgramLimitCacheConf 节目限购阈值缓存配置
type ProgramLimitCacheConf struct {
	TTL         time.Duration `json:",default=5m"` // 命中值过期时间，上限 1h
	NotFoundTTL time.Duration `json:",default=1m"` // 节目不存在负缓存过期时间，上限 1h
}

// validate 校验缓存过期时间：必须大于 0 且不超过上限
func (c ProgramLimitCacheConf) validate() error {
	if c.TTL <= 0 || c.TTL > maxProgramLimitCacheTTL {
		return fmt.Errorf("order 配置非法: ProgramLimitCache.TTL 必须在 0~%s 之间", maxProgramLimitCacheTTL)
	}
	if c.NotFoundTTL <= 0 || c.NotFoundTTL > maxProgramLimitCacheTTL {
		return fmt.Errorf("order 配置非法: ProgramLimitCache.NotFoundTTL 必须在 0~%s 之间", maxProgramLimitCacheTTL)
	}
	return nil
}

// DelayCancelConf 延迟关单消费者配置，全部有默认封顶
type DelayCancelConf struct {
	Enabled     bool          `json:",default=true"` // 消费者开关，关闭后不启动后台消费
	Interval    time.Duration `json:",default=1s"`   // 扫描间隔
	BatchSize   int           `json:",default=200"`  // 单轮扫描上限
	BackoffBase time.Duration `json:",default=5s"`   // 失败退避基数
	BackoffMax  time.Duration `json:",default=1m"`   // 失败退避上限
}

// validate 校验延迟关单配置，关闭时跳过；非正时长或退避倒挂直接拒绝启动
func (c DelayCancelConf) validate() error {
	if !c.Enabled {
		return nil
	}
	if c.Interval <= 0 || c.BatchSize <= 0 || c.BackoffBase <= 0 || c.BackoffMax < c.BackoffBase {
		return fmt.Errorf("delay cancel 配置非法: interval=%s batch=%d backoff=%s~%s",
			c.Interval, c.BatchSize, c.BackoffBase, c.BackoffMax)
	}
	return nil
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

// validate 校验 outbox 配置，关闭时跳过；非正时长或退避倒挂直接拒绝启动
func (c OutboxConf) validate() error {
	if !c.Enabled {
		return nil
	}
	if c.Interval <= 0 || c.BatchSize <= 0 || c.Lease <= 0 ||
		c.MaxRetry <= 0 || c.BackoffBase <= 0 ||
		c.BackoffMax < c.BackoffBase {
		return fmt.Errorf("outbox 配置非法: interval=%s batch=%d lease=%s maxRetry=%d backoff=%s~%s",
			c.Interval, c.BatchSize, c.Lease, c.MaxRetry, c.BackoffBase, c.BackoffMax)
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
