package rocketmq

import (
	"context"
	"errors"
	"fmt"
	"sync"

	rocketmq "github.com/apache/rocketmq-clients/golang/v5"
	"github.com/apache/rocketmq-clients/golang/v5/credentials"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
)

// Producer 提供 RocketMQ 同步发送与幂等启停
type Producer struct {
	client    rocketmq.Producer
	startOnce sync.Once
	stopOnce  sync.Once
}

var _ infra.LifecycleComponent = (*Producer)(nil)

// NewProducer 使用配置构造生产者，不建立网络连接
func NewProducer(config *Config) (*Producer, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	client, err := rocketmq.NewProducer(
		&rocketmq.Config{
			Endpoint:    config.Endpoint,
			Credentials: &credentials.SessionCredentials{AccessKey: config.Credentials.AccessKey, AccessSecret: config.Credentials.AccessSecret},
		},
		rocketmq.WithTopics(config.Topic),
	)
	if err != nil {
		return nil, fmt.Errorf("构造 RocketMQ Producer: %w", err)
	}
	return &Producer{client: client}, nil
}

// Start 启动底层客户端，重复调用只生效一次
func (p *Producer) Start() {
	p.startOnce.Do(func() {
		if err := p.client.Start(); err != nil {
			logx.Errorf("[rocketmq] Producer 启动失败: %v", err)
		}
	})
}

// Stop 关闭底层客户端，重复调用只生效一次
func (p *Producer) Stop() {
	p.stopOnce.Do(func() {
		if err := p.client.GracefulStop(); err != nil {
			logx.Errorf("[rocketmq] Producer 关闭失败: %v", err)
		}
	})
}

// SendSync 同步发送一条消息，收到非空回执后返回 nil
func (p *Producer) SendSync(ctx context.Context, message *Message) error {
	native, err := buildNativeMessage(message)
	if err != nil {
		return err
	}
	receipts, err := p.client.Send(ctx, native)
	if err != nil {
		return err
	}
	if len(receipts) == 0 || receipts[0] == nil || receipts[0].MessageID == "" {
		return errors.New("RocketMQ 发送未收到有效回执")
	}
	return nil
}

func buildNativeMessage(message *Message) (*rocketmq.Message, error) {
	if message == nil || message.Topic == "" {
		return nil, errors.New("RocketMQ 消息主题不能为空")
	}
	body, payloadType, err := encodePayload(message.Payload)
	if err != nil {
		return nil, err
	}
	native := &rocketmq.Message{Topic: message.Topic, Body: body}
	native.SetKeys(message.Key)
	if message.Group != "" {
		native.SetMessageGroup(message.Group)
	}
	native.AddProperty(payloadTypeProperty, payloadType)
	if message.EventId != "" {
		native.AddProperty(eventIdProperty, message.EventId)
	}
	if !message.DelayAt.IsZero() {
		native.SetDelayTimestamp(message.DelayAt)
	}
	return native, nil
}
