package logic

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// sinkRecorder 记录写出的帧，用于断言帧序与帧内容
type sinkRecorder struct {
	frames []vo.Event
}

func (r *sinkRecorder) Emit(_ context.Context, e vo.Event) error {
	r.frames = append(r.frames, e)
	return nil
}

// sinkClock 可注入推进的时钟
type sinkClock struct {
	t time.Time
}

func (c *sinkClock) now() time.Time { return c.t }

func (c *sinkClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newSinkRun() *entity.AgentRun {
	return entity.NewAgentRun("run-1", "conv-1", 1001)
}

func newSinkClock() *sinkClock {
	return &sinkClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func sinkEmitOK(t *testing.T, sink *EventSink, e vo.Event) {
	t.Helper()
	if err := sink.Emit(context.Background(), e); err != nil {
		t.Fatalf("写帧 %s 失败: %v", e.Name(), err)
	}
}

func TestEventSinkToolResultSnapshot(t *testing.T) {
	rec := &sinkRecorder{}
	clock := newSinkClock()
	reads := 0
	sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
		reads++
		return enum.RunStatusRunning, nil
	}, func() {}, clock.now)

	cards := []*vo.ProgramCard{{
		ProgramCardBase: &vo.ProgramCardBase{ProgramId: 11, Title: "测试演出"},
	}}
	dropped := []enum.Slot{enum.SlotTimePref}
	sinkEmitOK(t, sink, &vo.ToolResult{
		EventName: "tool.result",
		Value:     &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_program"}, ProgramCards: cards, DroppedConstraints: dropped},
	})

	if len(rec.frames) != 2 {
		t.Fatalf("期望 2 帧，实际 %d 帧", len(rec.frames))
	}
	if rec.frames[0].Name() != "CUSTOM" {
		t.Fatalf("期望首帧 CUSTOM，实际 %s", rec.frames[0].Name())
	}
	if rec.frames[1].Name() != "STATE_SNAPSHOT" {
		t.Fatalf("期望次帧 STATE_SNAPSHOT，实际 %s", rec.frames[1].Name())
	}
	snapshot, ok := rec.frames[1].(*vo.StateSnapshot)
	if !ok {
		t.Fatalf("状态快照类型错误: %T", rec.frames[1])
	}
	if snapshot.Status != enum.RunStatusRunning {
		t.Fatalf("期望快照状态 running，实际 %s", snapshot.Status)
	}
	if !reflect.DeepEqual(snapshot.ProgramCards, cards) {
		t.Fatalf("快照节目卡与工具结果不一致: %+v", snapshot.ProgramCards)
	}
	if !reflect.DeepEqual(snapshot.DroppedConstraints, dropped) {
		t.Fatalf("快照丢弃约束与工具结果不一致: %+v", snapshot.DroppedConstraints)
	}
	if reads != 1 {
		t.Fatalf("期望读回 1 次，实际 %d 次", reads)
	}
}

// TestEventSinkNonSearchResultKeepsCards 验证同轮检索后的记忆写入不补发快照且节目卡保留
func TestEventSinkNonSearchResultKeepsCards(t *testing.T) {
	rec := &sinkRecorder{}
	clock := newSinkClock()
	sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
		return enum.RunStatusRunning, nil
	}, func() {}, clock.now)

	cards := []*vo.ProgramCard{{ProgramCardBase: &vo.ProgramCardBase{ProgramId: 21, Title: "检索命中"}}}
	sinkEmitOK(t, sink, &vo.ToolResult{
		EventName: "tool.result",
		Value:     &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_programs"}, ProgramCards: cards},
	})
	sinkEmitOK(t, sink, &vo.ToolResult{
		EventName: "tool.result",
		Value:     &vo.RememberPreferenceResult{ToolPayload: vo.ToolPayload{Tool: "remember_preference"}, Items: []*vo.RememberPreferenceItemResult{{Slot: "genre_prefer", Value: "话剧", Written: true}}},
	})

	if len(rec.frames) != 3 {
		t.Fatalf("记忆写入不应补发快照，期望 3 帧，实际 %d 帧", len(rec.frames))
	}
	if rec.frames[0].Name() != "CUSTOM" || rec.frames[1].Name() != "STATE_SNAPSHOT" || rec.frames[2].Name() != "CUSTOM" {
		t.Fatalf("帧序不符: %s, %s, %s", rec.frames[0].Name(), rec.frames[1].Name(), rec.frames[2].Name())
	}

	sinkEmitOK(t, sink, &vo.RunFinished{RunId: "run-1", ConversationId: "conv-1", Status: enum.RunStatusFinished})
	if len(rec.frames) != 5 {
		t.Fatalf("终态应补发快照与收口帧，期望 5 帧，实际 %d 帧", len(rec.frames))
	}
	snapshot, ok := rec.frames[3].(*vo.StateSnapshot)
	if !ok {
		t.Fatalf("终态快照类型错误: %T", rec.frames[3])
	}
	if !reflect.DeepEqual(snapshot.ProgramCards, cards) {
		t.Fatalf("记忆写入后节目卡应保留: %+v", snapshot.ProgramCards)
	}
}

// TestEventSinkEmptySearchResultRefreshesCards 验证检索空结果补发空节目卡快照
func TestEventSinkEmptySearchResultRefreshesCards(t *testing.T) {
	rec := &sinkRecorder{}
	clock := newSinkClock()
	sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
		return enum.RunStatusRunning, nil
	}, func() {}, clock.now)

	sinkEmitOK(t, sink, &vo.ToolResult{
		EventName: "tool.result",
		Value:     &vo.SearchProgramsResult{ToolPayload: vo.ToolPayload{Tool: "search_programs"}, ProgramCards: []*vo.ProgramCard{}},
	})

	if len(rec.frames) != 2 {
		t.Fatalf("检索结果必须补发快照，期望 2 帧，实际 %d 帧", len(rec.frames))
	}
	snapshot, ok := rec.frames[1].(*vo.StateSnapshot)
	if !ok {
		t.Fatalf("状态快照类型错误: %T", rec.frames[1])
	}
	if len(snapshot.ProgramCards) != 0 {
		t.Fatalf("空检索结果应刷新为空节目卡列表: %+v", snapshot.ProgramCards)
	}
}

func TestEventSinkTerminalFrameUnique(t *testing.T) {
	rec := &sinkRecorder{}
	clock := newSinkClock()
	reads := 0
	sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
		reads++
		return enum.RunStatusRunning, nil
	}, func() {}, clock.now)

	sinkEmitOK(t, sink, &vo.RunFinished{RunId: "run-1", ConversationId: "conv-1", Status: enum.RunStatusFinished})

	if len(rec.frames) != 2 {
		t.Fatalf("期望 2 帧，实际 %d 帧", len(rec.frames))
	}
	if rec.frames[0].Name() != "STATE_SNAPSHOT" {
		t.Fatalf("期望首帧为终态快照，实际 %s", rec.frames[0].Name())
	}
	snapshot, ok := rec.frames[0].(*vo.StateSnapshot)
	if !ok || snapshot.Status != enum.RunStatusFinished {
		t.Fatalf("终态快照状态错误: %+v", rec.frames[0])
	}
	if rec.frames[1].Name() != "RUN_FINISHED" {
		t.Fatalf("期望末帧 RUN_FINISHED，实际 %s", rec.frames[1].Name())
	}
	if reads != 0 {
		t.Fatalf("终态帧后不应读回，实际读回 %d 次", reads)
	}

	before := len(rec.frames)
	err := sink.Emit(context.Background(), &vo.TextMessageContent{MessageId: "m1", Delta: "迟到的片段"})
	if !errors.Is(err, errorx.ErrRunTerminal) {
		t.Fatalf("期望收口后返回 7005，实际 %v", err)
	}
	if len(rec.frames) != before {
		t.Fatalf("收口后不应再写帧，帧数由 %d 变为 %d", before, len(rec.frames))
	}
}

func TestEventSinkReadBackThrottle(t *testing.T) {
	t.Run("间隔不足一秒不读回", func(t *testing.T) {
		rec := &sinkRecorder{}
		clock := newSinkClock()
		reads := 0
		sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
			reads++
			return enum.RunStatusRunning, nil
		}, func() {}, clock.now)

		content := &vo.TextMessageContent{MessageId: "m1", Delta: "a"}
		sinkEmitOK(t, sink, content)
		if reads != 1 {
			t.Fatalf("首次写帧应读回 1 次，实际 %d 次", reads)
		}

		clock.advance(500 * time.Millisecond)
		sinkEmitOK(t, sink, content)
		if reads != 1 {
			t.Fatalf("距上次读回不足 1s 不应读回，实际 %d 次", reads)
		}
	})

	t.Run("间隔达到一秒读回取消", func(t *testing.T) {
		rec := &sinkRecorder{}
		clock := newSinkClock()
		reads := 0
		cancelled := false
		status := enum.RunStatusRunning
		sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
			reads++
			return status, nil
		}, func() { cancelled = true }, clock.now)

		content := &vo.TextMessageContent{MessageId: "m1", Delta: "a"}
		sinkEmitOK(t, sink, content)
		if cancelled {
			t.Fatal("运行中不应取消")
		}

		status = enum.RunStatusCancelled
		clock.advance(time.Second)
		sinkEmitOK(t, sink, content)
		if reads != 2 {
			t.Fatalf("距上次读回达到 1s 应再读回，实际 %d 次", reads)
		}
		if !cancelled {
			t.Fatal("读回 cancelled 后应调用 cancel")
		}
	})
}

func TestEventSinkReadBackErrorKeepsFrame(t *testing.T) {
	rec := &sinkRecorder{}
	clock := newSinkClock()
	sink := NewEventSink(rec, newSinkRun(), func(context.Context) (enum.RunStatus, error) {
		return "", errors.New("读库失败")
	}, func() {}, clock.now)

	if err := sink.Emit(context.Background(), &vo.TextMessageContent{MessageId: "m1", Delta: "a"}); err != nil {
		t.Fatalf("读回失败不应中断写帧，实际返回 %v", err)
	}
	if len(rec.frames) != 1 || rec.frames[0].Name() != "TEXT_MESSAGE_CONTENT" {
		t.Fatalf("帧未写出: %+v", rec.frames)
	}
}
