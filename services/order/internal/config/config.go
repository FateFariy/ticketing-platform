// Package config 定义 order 服务的运行时配置
package config

import (
	"fmt"
	"slices"
	"time"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
)

// Config order 服务的运行时配置
type Config struct {
	pkgconfig.BaseConfig
	Order OrderConf `json:",optional"`
}

// OrderConf 订单专属配置块
type OrderConf struct {
	Strategy      string        `json:",default=v3_local"` // 下单策略
	PayTimeout    time.Duration `json:",default=15m"`      // 支付超时，也是延迟取消到期时间
	IdempotentTTL time.Duration `json:",default=3s"`       // 下单幂等窗口
	LockTTL       time.Duration `json:",default=3s"`       // 订单号维度锁 TTL
}

// Validate 校验订单配置，非法策略或非正时长直接拒绝启动
func (c OrderConf) Validate() error {
	if !slices.Contains(logic.StrategyNames, c.Strategy) {
		return fmt.Errorf("下单策略 %q 非法，可选值：%v", c.Strategy, logic.StrategyNames)
	}
	if c.PayTimeout <= 0 || c.IdempotentTTL <= 0 || c.LockTTL <= 0 {
		return fmt.Errorf("支付超时、幂等窗口与锁 TTL 必须为正数")
	}
	return nil
}
