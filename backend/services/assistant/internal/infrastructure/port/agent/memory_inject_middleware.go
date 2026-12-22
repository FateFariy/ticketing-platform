package agent

import (
	"context"

	"github.com/cloudwego/eino/adk"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// memoryInjectMiddleware 把本轮工作记忆块与长期偏好块按固定顺序注入系统指令；无记忆块时保持构造期指令不变
type memoryInjectMiddleware struct {
	adk.BaseChatModelAgentMiddleware
}

var _ adk.ChatModelAgentMiddleware = (*memoryInjectMiddleware)(nil)

// BeforeAgent 在每轮模型调用前依次把工作记忆块、长期偏好块拼到指令尾部，各自非空才拼接
func (h *memoryInjectMiddleware) BeforeAgent(ctx context.Context, runCtx *adk.ChatModelAgentContext) (context.Context, *adk.ChatModelAgentContext, error) {
	if block := adapter.WorkingMemoryBlockFrom(ctx); block != "" {
		runCtx.Instruction += "\n\n" + block
	}
	if block := adapter.MemoryBlockFrom(ctx); block != "" {
		runCtx.Instruction += "\n\n" + block
	}
	return ctx, runCtx, nil
}
