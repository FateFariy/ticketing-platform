package rocketmq

import (
	"errors"

	rocketmq "github.com/apache/rocketmq-clients/golang/v5"
)

func init() {
	// 本地 gRPC proxy 使用明文端口，关闭客户端默认 TLS 避免握手失败
	rocketmq.EnableSsl = false
}

// Credentials RocketMQ 访问凭证
type Credentials struct {
	AccessKey    string `json:"AccessKey"`    // 访问密钥
	AccessSecret string `json:"AccessSecret"` // 访问密钥对应的秘密
}

// BaseConfig RocketMQ 连接配置，同服务内所有业务 topic 共用
type BaseConfig struct {
	Endpoint    string      `json:"Endpoint"`    // gRPC proxy 地址
	Credentials Credentials `json:"Credentials"` // 访问凭证
}

// Validate 校验连接配置完整性，缺失配置时拒绝装配
func (c *BaseConfig) Validate() error {
	if c == nil || c.Endpoint == "" {
		return errors.New("RocketMQ endpoint 不能为空")
	}
	if c.Credentials.AccessKey == "" || c.Credentials.AccessSecret == "" {
		return errors.New("RocketMQ 访问凭证不能为空")
	}
	return nil
}

// TopicConfig 业务 topic 的发布或订阅配置
type TopicConfig struct {
	Topic string `json:"Topic"` // 发布或订阅主题
	Group string `json:"Group"` // 生产者标识或消费者组
}

// Validate 校验 topic 配置完整性，缺失配置时拒绝装配
func (c *TopicConfig) Validate() error {
	if c == nil || c.Topic == "" {
		return errors.New("RocketMQ topic 不能为空")
	}
	if c.Group == "" {
		return errors.New("RocketMQ group 不能为空")
	}
	return nil
}

// Config RocketMQ 连接与主题配置，SDK 构造入参；内嵌连接与业务 topic 配置以复用字段与校验
type Config struct {
	BaseConfig
	TopicConfig
}

// Compose 组合连接配置与业务 topic 配置为 SDK 所需的完整配置
func (c *BaseConfig) Compose(topic TopicConfig) Config {
	return Config{BaseConfig: *c, TopicConfig: topic}
}

// Validate 校验配置完整性，缺失配置时拒绝装配
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("RocketMQ 配置不能为空")
	}
	if err := c.BaseConfig.Validate(); err != nil {
		return err
	}
	return c.TopicConfig.Validate()
}
