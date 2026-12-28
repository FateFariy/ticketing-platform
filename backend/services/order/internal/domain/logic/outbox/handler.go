// Package outbox 实现 order 的 outbox 中继与投递处理器
package outbox

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// Handler 承担一条 outbox 消息的投递动作，中继只负责生命周期
type Handler interface {
	// MessageType 返回本处理器负责的消息类型
	MessageType() enum.MsgType

	// Handle 执行一次投递，不可重试错误须包装 ErrUnrecoverable
	Handle(ctx context.Context, message *entity.OutboxMessage) error
}
