// Package outbox 实现 order 的 outbox 中继与按消息类型注册的投递处理器
package outbox

import (
	"context"
	"errors"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// ErrUnrecoverable 不可重试的 outbox 消息错误：payload 解析失败或消息类型未知
var ErrUnrecoverable = errors.New("不可重试的 outbox 消息")

// Handler 按消息类型承担 outbox 投递动作，中继只负责生命周期
type Handler interface {
	// MessageType 返回本处理器负责的消息类型
	MessageType() enum.MsgType

	// Handle 执行一次投递，不可重试错误须包装 ErrUnrecoverable
	Handle(ctx context.Context, message *entity.OutboxMessage) error
}
