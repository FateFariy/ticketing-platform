package logic

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic/outbox"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
)

// OutboxDispatcher 事务提交后的快路径派发端口，由 outbox.Relay 实现
type OutboxDispatcher interface {
	// DispatchOne 抢占并派发单条消息，成功后按消息类型推进状态；被其他实例抢占时直接返回 nil
	DispatchOne(ctx context.Context, message *entity.OutboxMessage) error
}

var _ OutboxDispatcher = (*outbox.Relay)(nil)
