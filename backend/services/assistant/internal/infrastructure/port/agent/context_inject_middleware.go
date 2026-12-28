package agent

import (
	"context"
	"time"

	"github.com/cloudwego/eino/adk"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// contextInjectMiddleware 把当前时间块、本轮工作记忆块与长期偏好块按固定顺序注入系统指令
type contextInjectMiddleware struct {
	adk.BaseChatModelAgentMiddleware
	now func() time.Time
}

var _ adk.ChatModelAgentMiddleware = (*contextInjectMiddleware)(nil)

// BeforeAgent 在每轮模型调用前依次把当前时间块、工作记忆块、长期偏好块拼到指令尾部，各自非空才拼接
func (h *contextInjectMiddleware) BeforeAgent(ctx context.Context, runCtx *adk.ChatModelAgentContext) (context.Context, *adk.ChatModelAgentContext, error) {
	if h.now != nil {
		runCtx.Instruction += "\n\n当前时间：" + utils.FormatDateTime(h.now()) + "（UTC+8）"
	}
	if block := adapter.WorkingMemoryBlockFrom(ctx); block != "" {
		runCtx.Instruction += "\n\n" + block
	}
	if block := adapter.MemoryBlockFrom(ctx); block != "" {
		runCtx.Instruction += "\n\n" + block
	}
	return ctx, runCtx, nil
}
