package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// bridgeTool 把领域工具适配为 eino 可调用工具，工具元信息在构造期生成并缓存
type bridgeTool[I any, O any] struct {
	tool tools.Tool[I, O]
	info *schema.ToolInfo
}

var _ tool.InvokableTool = (*bridgeTool[any, any])(nil)

// NewBridgeTool 把领域工具适配为 eino 可调用工具；TOOL_CALL_RESULT 帧在调用期从 ctx 取本轮发射口
func NewBridgeTool[I any, O any](t tools.Tool[I, O]) (tool.InvokableTool, error) {
	info, err := toolutils.GoStruct2ToolInfo[I](t.Name(), t.Description())
	if err != nil {
		return nil, fmt.Errorf("构造 eino 工具 %s: %w", t.Name(), err)
	}
	return &bridgeTool[I, O]{tool: t, info: info}, nil
}

// Info 返回构造期缓存的 eino 工具元信息
func (b *bridgeTool[I, O]) Info(_ context.Context) (*schema.ToolInfo, error) {
	return b.info, nil
}

// InvokableRun 解析模型入参后调用领域工具，拆出双视图并下发 TOOL_CALL_RESULT 帧
func (b *bridgeTool[I, O]) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	var in I
	if err := json.Unmarshal([]byte(argumentsInJSON), &in); err != nil {
		return "", fmt.Errorf("解析 eino 工具 %s 入参: %w", b.tool.Name(), err)
	}

	toolName := b.tool.Name()
	out, invokeErr := b.tool.Invoke(ctx, &in)
	if invokeErr == nil && (out == nil || out.Result == nil) {
		invokeErr = errors.New("工具未返回结果")
	}
	if invokeErr != nil {
		// 用户取消不能被伪装成工具错误，也不下发 TOOL_CALL_RESULT 帧
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		emitToolCallResult(ctx, &vo.ToolFailure{ToolPayload: vo.ToolPayload{Tool: toolName}, Error: invokeErr.Error()})
		return "[error] " + invokeErr.Error(), nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}
	emitToolCallResult(ctx, out.Result)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}
	return out.ModelView, nil
}

// emitToolCallResult 构造 TOOL_CALL_RESULT 帧并经 ctx 发射口下发；未携带发射口时静默跳过，不影响工具结果
func emitToolCallResult(ctx context.Context, value vo.ToolResultPayload) {
	emit := adapter.EmitterFrom(ctx)
	if emit == nil {
		return
	}
	content, err := json.Marshal(value)
	if err != nil {
		logx.Errorf("assistant 序列化 TOOL_CALL_RESULT 载荷失败，tool=%s, err=%v", value.ToolName(), err)
		return
	}
	ev := vo.NewToolCallResult(compose.GetToolCallID(ctx), string(content))
	if err = emit.Emit(ctx, ev); err != nil {
		logx.Errorf("assistant 发送 TOOL_CALL_RESULT 帧失败，tool=%s, err=%v", value.ToolName(), err)
	}
}

// newToolFrameGate 包装 Emitter：TOOL_CALL_RESULT 帧等待所有已开始的工具调用发完 TOOL_CALL_END 后再转发
func newToolFrameGate(next adapter.Emitter) *toolFrameGate {
	return &toolFrameGate{next: next, changed: make(chan struct{})}
}

// toolFrameGate 帧序门，保证 TOOL_CALL_RESULT 不早于对应 TOOL_CALL_END；只在等待条件成立前阻塞工具执行 goroutine
type toolFrameGate struct {
	next adapter.Emitter

	mu      sync.Mutex
	started bool          // 本轮是否已下发过 TOOL_CALL_START，未下发前结果帧必须等待
	pending int           // 已开始但未结束的工具调用数
	changed chan struct{} // 计数变化广播口，每次归零前关闭并替换
}

var _ adapter.Emitter = (*toolFrameGate)(nil)

// Emit 维护未结束工具调用计数，并在调用帧下发前或计数归零前阻塞 TOOL_CALL_RESULT 帧，其余帧直接转发
func (g *toolFrameGate) Emit(ctx context.Context, e vo.Event) error {
	switch e.(type) {
	case *vo.ToolCallStart:
		g.mu.Lock()
		g.started = true
		g.pending++
		g.mu.Unlock()
		return g.next.Emit(ctx, e)
	case *vo.ToolCallEnd:
		err := g.next.Emit(ctx, e)
		g.mu.Lock()
		g.pending--
		close(g.changed)
		g.changed = make(chan struct{})
		g.mu.Unlock()
		return err
	case *vo.ToolCallResult:
		if err := g.waitPending(ctx); err != nil {
			return err
		}
		return g.next.Emit(ctx, e)
	default:
		return g.next.Emit(ctx, e)
	}
}

// waitPending 阻塞到已下发 TOOL_CALL_START 且未结束工具调用计数归零，期间响应 ctx 取消
func (g *toolFrameGate) waitPending(ctx context.Context) error {
	for {
		g.mu.Lock()
		if g.started && g.pending <= 0 {
			g.mu.Unlock()
			return nil
		}
		changed := g.changed
		g.mu.Unlock()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}
