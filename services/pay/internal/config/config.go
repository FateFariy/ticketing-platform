package config

import pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"

// PayConfig 支付渠道扁平配置
type PayConfig struct {
	EnabledChannels []string `json:",optional"` // 已启用渠道列表，如 ["mock"]
}

// Config pay 服务配置
type Config struct {
	pkgconfig.BaseConfig
	Pay PayConfig
}
