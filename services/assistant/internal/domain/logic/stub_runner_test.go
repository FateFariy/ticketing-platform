package logic

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// fakeEmitter 记录事件序列，可按需返回固定错误
type fakeEmitter struct {
	events []vo.Event
	err    error
}

var _ adapter.Emitter = (*fakeEmitter)(nil)

// Emit 记录事件并返回预设错误
func (f *fakeEmitter) Emit(_ context.Context, e vo.Event) error {
	f.events = append(f.events, e)
	return f.err
}

// TestStubAgentRunnerAgentRun 覆盖正常回显、上下文取消与发送失败三条路径
func TestStubAgentRunnerAgentRun(t *testing.T) {
	const message = "你好，请帮我查两张票"

	t.Run("正常回显", func(t *testing.T) {
		emit := &fakeEmitter{}
		runner := NewStubAgentRunner(0)

		result, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: message}, emit)
		if err != nil {
			t.Fatalf("期望无错误，实际 %v", err)
		}
		if result.FinalText != message || result.Steps != 1 {
			t.Fatalf("结果不符，实际 %+v", result)
		}

		if len(emit.events) < 3 {
			t.Fatalf("帧数过少：%d", len(emit.events))
		}
		start, ok := emit.events[0].(*vo.TextMessageStart)
		if !ok || start.MessageId != "msg_1" || start.Role != "assistant" {
			t.Fatalf("首帧应为 TEXT_MESSAGE_START，实际 %#v", emit.events[0])
		}
		end, ok := emit.events[len(emit.events)-1].(*vo.TextMessageEnd)
		if !ok || end.MessageId != "msg_1" {
			t.Fatalf("末帧应为 TEXT_MESSAGE_END，实际 %#v", emit.events[len(emit.events)-1])
		}

		var sb strings.Builder
		for _, e := range emit.events[1 : len(emit.events)-1] {
			content, ok := e.(*vo.TextMessageContent)
			if !ok {
				t.Fatalf("中间帧应为 TEXT_MESSAGE_CONTENT，实际 %#v", e)
			}
			if content.MessageId != "msg_1" {
				t.Fatalf("消息标识不符：%s", content.MessageId)
			}
			sb.WriteString(content.Delta)
		}
		if sb.String() != message {
			t.Fatalf("增量拼接不符，实际 %q", sb.String())
		}
	})

	t.Run("上下文已取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		emit := &fakeEmitter{}
		runner := NewStubAgentRunner(0)

		result, err := runner.AgentRun(ctx, &vo.RunInput{Message: message}, emit)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("期望 context.Canceled，实际 %v", err)
		}
		if result != nil {
			t.Fatalf("期望结果为 nil，实际 %+v", result)
		}
		if len(emit.events) != 0 {
			t.Fatalf("取消后不应产生帧，实际 %d", len(emit.events))
		}
	})

	t.Run("发送失败仍返回成功结果", func(t *testing.T) {
		emit := &fakeEmitter{err: errors.New("客户端已断开")}
		runner := NewStubAgentRunner(time.Millisecond)

		result, err := runner.AgentRun(context.Background(), &vo.RunInput{Message: message}, emit)
		if err != nil {
			t.Fatalf("期望无错误，实际 %v", err)
		}
		if result.FinalText != message || result.Steps != 1 {
			t.Fatalf("结果不符，实际 %+v", result)
		}
		// 全部片段仍逐帧尝试发送，仅首帧与末帧固定，中间帧数由切分决定
		if len(emit.events) != 2+len(splitByRunes(message, stubChunkRunes)) {
			t.Fatalf("帧数不符，实际 %d", len(emit.events))
		}
	})

	t.Run("中途取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		emit := &interruptingEmitter{cancel: cancel}
		runner := NewStubAgentRunner(time.Millisecond)

		result, err := runner.AgentRun(ctx, &vo.RunInput{Message: message}, emit)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("期望 context.Canceled，实际 %v", err)
		}
		if result != nil {
			t.Fatalf("期望结果为 nil，实际 %+v", result)
		}
	})
}

// interruptingEmitter 首次发帧后取消上下文，用于模拟运行中被中断
type interruptingEmitter struct {
	cancel context.CancelFunc
}

var _ adapter.Emitter = (*interruptingEmitter)(nil)

// Emit 记录调用后立即取消上下文
func (i *interruptingEmitter) Emit(_ context.Context, _ vo.Event) error {
	i.cancel()
	return nil
}
