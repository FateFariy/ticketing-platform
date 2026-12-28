// Package config 承载 user 服务的运行时配置
package config

import (
	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
)

// Config user 服务运行时配置
type Config struct {
	pkgconfig.BaseConfig
}
