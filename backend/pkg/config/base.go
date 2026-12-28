// Package config 提供统一的配置加载工具
// 各服务的 Config struct 可内嵌 BaseConfig 复用 Http/Auth/Mysql/Redis/Grpc 基础块
package config

import (
	"flag"
	"log"
	"time"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
)

// LoadConfig 从 YAML 加载配置到 c
// -f flag 覆盖 defaultPath；默认路径用于测试与非显式调用场景
// YAML 非法、路径不存在或校验失败时直接终止进程（fail-fast）
func LoadConfig(c any, defaultPath string) {
	configFile := flag.String("f", defaultPath, "the config file")
	if !flag.Parsed() {
		flag.Parse()
	}
	conf.MustLoad(*configFile, c, conf.UseEnv())
	if v, ok := c.(interface{ Validate() error }); ok {
		if err := v.Validate(); err != nil {
			log.Fatalf("配置校验失败: %v", err)
		}
	}
}

// BaseConfig 各服务共享的基础配置块
type BaseConfig struct {
	Http  rest.RestConf      `json:",optional"` // HTTP 服务端配置
	Rpc   zrpc.RpcServerConf `json:",optional"` // RPC 服务端配置
	Auth  AuthConf           `json:",optional"` // 鉴权配置
	Mysql infra.MySQLConf    `json:",optional"` // MySQL 连接配置
	Redis infra.RedisConf    `json:",optional"` // Redis 连接配置
	Grpc  GrpcConf           `json:",optional"` // 出站 gRPC 地址配置
}

// AuthConf 鉴权配置
type AuthConf struct {
	Secret        string        `json:",optional"`     // access token 鉴权密钥
	Expire        time.Duration `json:",default=30m"`  // access token 有效期
	RefreshSecret string        `json:",optional"`     // refresh token 鉴权密钥
	RefreshExpire time.Duration `json:",default=168h"` // refresh token 有效期，默认 7 天
}

// GrpcConf 出站 gRPC 服务地址
type GrpcConf struct {
	ProgramAddr string `json:",optional"` // 节目服务地址
	OrderAddr   string `json:",optional"` // 订单服务地址
	PayAddr     string `json:",optional"` // 支付服务地址
	UserAddr    string `json:",optional"` // 用户服务地址
}
