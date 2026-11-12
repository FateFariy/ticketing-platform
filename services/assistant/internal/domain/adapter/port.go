package adapter

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// Emitter 按轮的事件发射口，实现将事件写入 SSE 流
type Emitter interface {
	Emit(ctx context.Context, e vo.Event) error
}

// AgentRunner 单轮生成端口，A2 用确定性桩实现，A3 替换为真实编排
type AgentRunner interface {
	AgentRun(ctx context.Context, in *vo.RunInput, emit Emitter) (*vo.RunResult, error)
}

// AbortSignal 本域跨实例中止信号
type AbortSignal interface {
	Publish(ctx context.Context, runId string) error
	Subscribe(ctx context.Context, onAbort func(runId string)) error
}
