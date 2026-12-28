// Package rocketmq 提供与业务无关的 RocketMQ 生产者和消费者封装
package rocketmq

import (
	"context"
	"errors"
	"reflect"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

const (
	payloadTypeProperty = "payload-type" // 消息体 proto 类型属性
	eventIdProperty     = "event-id"     // 业务事件标识属性
	dlqAttemptThreshold = 3              // 与 broker 下发 maxAttempts 对齐的告警阈值
)

// Message 消息载体，Payload 由 MQ 层负责序列化与反序列化
type Message struct {
	Topic           string    // 消息主题
	Key             string    // 业务键，作为消息 key
	Group           string    // 顺序组，orderNo，对应 FIFO messageGroup
	EventId         string    // 事件标识，用于日志与排障
	Payload         any       // proto.Message，MQ 层负责编解码
	DeliveryAttempt int32     // broker 已投递次数
	DelayAt         time.Time // 定时投递时刻，零值表示立即投递
}

// HandlerFunc 消费一条消息的回调，返回 error 表示需要重试
type HandlerFunc func(ctx context.Context, message *Message) error

func encodePayload(payload any) ([]byte, string, error) {
	message, ok := payload.(proto.Message)
	if !ok {
		return nil, "", errors.New("RocketMQ payload 必须是 proto.Message")
	}
	value := reflect.ValueOf(message)
	if !value.IsValid() || (value.Kind() == reflect.Ptr && value.IsNil()) {
		return nil, "", errors.New("RocketMQ payload 不能为空")
	}
	body, err := proto.Marshal(message)
	if err != nil {
		return nil, "", err
	}
	return body, string(proto.MessageName(message)), nil
}

func decodePayload(body []byte, payloadType string) (any, error) {
	if len(body) == 0 || payloadType == "" {
		return nil, errors.New("RocketMQ 消息缺少消息体或 payload 类型")
	}
	descriptor, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(payloadType))
	if err != nil {
		return nil, err
	}
	message := descriptor.New().Interface()
	if err := proto.Unmarshal(body, message); err != nil {
		return nil, err
	}
	return message, nil
}
