package rocketmq

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	rocketmq "github.com/apache/rocketmq-clients/golang/v5"
	"github.com/apache/rocketmq-clients/golang/v5/credentials"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
)

// Consumer 提供 RocketMQ 推模式消费、重试日志与幂等启停
type Consumer struct {
	client    rocketmq.PushConsumer
	startOnce sync.Once
	stopOnce  sync.Once
}

var _ infra.LifecycleComponent = (*Consumer)(nil)

// NewConsumer 使用配置构造消费者并订阅主题，不启动消费
func NewConsumer(config *Config, handler HandlerFunc) (*Consumer, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if handler == nil {
		return nil, errors.New("RocketMQ 消费回调不能为空")
	}
	client, err := rocketmq.NewPushConsumer(
		&rocketmq.Config{
			Endpoint:      config.Endpoint,
			Credentials:   &credentials.SessionCredentials{AccessKey: config.Credentials.AccessKey, AccessSecret: config.Credentials.AccessSecret},
			ConsumerGroup: config.Group,
		},
		rocketmq.WithPushSubscriptionExpressions(map[string]*rocketmq.FilterExpression{
			config.Topic: rocketmq.SUB_ALL,
		}),
		rocketmq.WithPushMessageListener(&rocketmq.FuncMessageListener{
			Consume: func(view *rocketmq.MessageView) rocketmq.ConsumerResult {
				message, err := toMessage(view)
				if err != nil {
					logx.Errorf("[rocketmq] 消息解析失败, 转入重试: %v", err)
					return rocketmq.FAILURE
				}
				if err := handler(context.Background(), message); err != nil {
					if message.DeliveryAttempt+1 >= dlqAttemptThreshold {
						logx.Errorf("[rocketmq] 消息 %s 投递 %d 次后仍失败, 即将进入 DLQ: %v",
							message.EventId, message.DeliveryAttempt+1, err)
					}
					return rocketmq.FAILURE
				}
				return rocketmq.SUCCESS
			},
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("构造 RocketMQ Consumer: %w", err)
	}
	return &Consumer{client: client}, nil
}

// Start 启动底层客户端，重复调用只生效一次
func (c *Consumer) Start() {
	c.startOnce.Do(func() {
		if err := c.client.Start(); err != nil {
			logx.Errorf("[rocketmq] Consumer 启动失败: %v", err)
		}
	})
}

// Stop 关闭底层客户端，重复调用只生效一次
func (c *Consumer) Stop() {
	c.stopOnce.Do(func() {
		if err := c.client.GracefulStop(); err != nil {
			logx.Errorf("[rocketmq] Consumer 关闭失败: %v", err)
		}
	})
}

func toMessage(view *rocketmq.MessageView) (*Message, error) {
	if view == nil {
		return nil, errors.New("RocketMQ 原生消息不能为空")
	}
	return decodeMessage(
		view.GetTopic(), view.GetBody(), view.GetProperties(),
		view.GetKeys(), view.GetMessageId(), view.GetDeliveryAttempt(),
	)
}

func decodeMessage(topic string, body []byte, properties map[string]string, keys []string, messageId string, attempt int32) (*Message, error) {
	payload, err := decodePayload(body, properties[payloadTypeProperty])
	if err != nil {
		return nil, err
	}
	eventId := properties[eventIdProperty]
	if eventId == "" {
		eventId = messageId
	}
	return &Message{
		Topic:           topic,
		Key:             strings.Join(keys, ","),
		EventId:         eventId,
		Payload:         payload,
		DeliveryAttempt: attempt,
	}, nil
}
