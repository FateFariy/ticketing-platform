package logic

import (
	"context"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// memoryTestReader 记忆读取端口替身
type memoryTestReader struct {
	calls int
	block string
}

var _ memory.PreferenceReader = (*memoryTestReader)(nil)

func (r *memoryTestReader) Recall(_ context.Context, _ int64) string {
	r.calls++
	return r.block
}

func (r *memoryTestReader) Tags(_ context.Context, _ int64) []*vo.TagCondition {
	return nil
}

// TestAssistantRunInjectsMemoryBlock 断言开启记忆时运行入参带注入块，关闭时为空串
func TestAssistantRunInjectsMemoryBlock(t *testing.T) {
	t.Run("开启注入", func(t *testing.T) {
		f := newLogicFixture()
		reader := &memoryTestReader{block: "以下为历史偏好，与本轮冲突以本轮为准"}
		f.memory = reader
		f.rebuildLogic()
		f.runner.text = "回答"

		if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
			t.Fatalf("运行返回错误: %v", err)
		}
		in := f.runner.inputSnapshot()
		if in == nil || in.MemoryBlock != reader.block {
			t.Fatalf("运行入参注入块不符: %+v", in)
		}
		if reader.calls != 1 {
			t.Fatalf("期望读取记忆 1 次，实际 %d 次", reader.calls)
		}
	})

	t.Run("关闭不注入", func(t *testing.T) {
		f := newLogicFixture()
		f.runner.text = "回答"

		if err := f.logic.Run(context.Background(), f.emitter, 1001, "你好"); err != nil {
			t.Fatalf("运行返回错误: %v", err)
		}
		in := f.runner.inputSnapshot()
		if in == nil || in.MemoryBlock != "" {
			t.Fatalf("记忆关闭时注入块应为空: %+v", in)
		}
	})
}
