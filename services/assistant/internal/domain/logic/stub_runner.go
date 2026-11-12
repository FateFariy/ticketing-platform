package logic

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	stubMessageId   = "msg_1"     // 桩运行器固定使用的助手消息标识
	stubMessageRole = "assistant" // 桩运行器固定使用的消息角色
	stubChunkRunes  = 4           // 每个文本增量片段包含的 rune 数，按 rune 切分保证多字节字符完整
)

// StubAgentRunner 确定性桩运行器：把用户消息按片段回显成助手文本流
type StubAgentRunner struct {
	interval time.Duration // 片段间隔，<=0 表示不等待
}

var _ adapter.AgentRunner = (*StubAgentRunner)(nil)

// NewStubAgentRunner 构造桩运行器
func NewStubAgentRunner(interval time.Duration) *StubAgentRunner {
	return &StubAgentRunner{interval: interval}
}

// AgentRun 依次推 TEXT_MESSAGE_START、若干 TEXT_MESSAGE_CONTENT、TEXT_MESSAGE_END，并返回完整回答
func (r *StubAgentRunner) AgentRun(ctx context.Context, in *vo.RunInput, emit adapter.Emitter) (*vo.RunResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := r.emitEvent(ctx, emit, &vo.TextMessageStart{MessageId: stubMessageId, Role: stubMessageRole}); err != nil {
		return nil, err
	}
	for _, delta := range splitByRunes(in.Message, stubChunkRunes) {
		if err := r.wait(ctx); err != nil {
			return nil, err
		}
		if err := r.emitEvent(ctx, emit, &vo.TextMessageContent{MessageId: stubMessageId, Delta: delta}); err != nil {
			return nil, err
		}
	}
	if err := r.emitEvent(ctx, emit, &vo.TextMessageEnd{MessageId: stubMessageId}); err != nil {
		return nil, err
	}
	return &vo.RunResult{FinalText: in.Message, Steps: 1}, nil
}

// emitEvent 发帧前检查取消状态；发送失败只记日志并继续生成，不改变生成结果
func (r *StubAgentRunner) emitEvent(ctx context.Context, emit adapter.Emitter, e vo.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := emit.Emit(ctx, e); err != nil {
		logx.Errorf("桩运行器发送事件 %s 失败: %v", e.Name(), err)
	}
	return nil
}

// wait 按片段间隔等待，期间感知上下文取消
func (r *StubAgentRunner) wait(ctx context.Context) error {
	if r.interval <= 0 {
		return nil
	}
	timer := time.NewTimer(r.interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// splitByRunes 按固定 rune 数切分文本，空文本返回空切片
func splitByRunes(text string, size int) []string {
	runes := []rune(text)
	chunks := make([]string, 0, (len(runes)+size-1)/size)
	for start := 0; start < len(runes); start += size {
		chunks = append(chunks, string(runes[start:min(start+size, len(runes))]))
	}
	return chunks
}
