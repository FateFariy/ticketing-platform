package config

import (
	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	mqconfig "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
)

// PayConfig 支付渠道扁平配置
type PayConfig struct {
	EnabledChannels []string `json:",optional"` // 已启用渠道列表，如 ["mock"]
}

// Config pay 服务配置
type Config struct {
	pkgconfig.BaseConfig
	Pay         PayConfig
	RocketMQ    mqconfig.BaseConfig  // RocketMQ 连接配置
	OrderEvents mqconfig.TopicConfig // 订单事件订阅主题配置
}

// Validate 校验支付服务专属配置
func (c Config) Validate() error {
	if err := c.RocketMQ.Validate(); err != nil {
		return err
	}
	return c.OrderEvents.Validate()
}
