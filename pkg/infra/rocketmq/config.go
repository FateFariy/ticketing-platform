package rocketmq

import "errors"

// Credentials RocketMQ 访问凭证
type Credentials struct {
	AccessKey    string `json:"AccessKey"`    // 访问密钥
	AccessSecret string `json:"AccessSecret"` // 访问密钥对应的秘密
}

// Config RocketMQ 连接与主题配置
type Config struct {
	Endpoint    string      `json:"Endpoint"`    // gRPC proxy 地址
	Credentials Credentials `json:"Credentials"` // 访问凭证
	Topic       string      `json:"Topic"`       // 发布或订阅主题
	Group       string      `json:"Group"`       // 生产者标识或消费者组
}

// Validate 校验配置完整性，缺失配置时拒绝装配
func (c *Config) Validate() error {
	if c == nil || c.Endpoint == "" {
		return errors.New("RocketMQ endpoint 不能为空")
	}
	if c.Credentials.AccessKey == "" || c.Credentials.AccessSecret == "" {
		return errors.New("RocketMQ 访问凭证不能为空")
	}
	if c.Topic == "" {
		return errors.New("RocketMQ topic 不能为空")
	}
	if c.Group == "" {
		return errors.New("RocketMQ group 不能为空")
	}
	return nil
}
