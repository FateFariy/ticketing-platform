package agent

import (
	"context"

	"github.com/cloudwego/eino/adk"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// memoryInjectMiddleware 把本轮长期记忆块注入系统指令；无记忆块时保持构造期指令不变
type memoryInjectMiddleware struct {
	adk.BaseChatModelAgentMiddleware
}

var _ adk.ChatModelAgentMiddleware = (*memoryInjectMiddleware)(nil)

// BeforeAgent 在每轮模型调用前把 ctx 中的记忆块拼到指令尾部
func (h *memoryInjectMiddleware) BeforeAgent(ctx context.Context, runCtx *adk.ChatModelAgentContext) (context.Context, *adk.ChatModelAgentContext, error) {
	block := adapter.MemoryBlockFrom(ctx)
	if block != "" {
		runCtx.Instruction += "\n\n" + block
	}
	return ctx, runCtx, nil
}
