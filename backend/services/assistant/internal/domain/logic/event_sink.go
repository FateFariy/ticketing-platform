package logic

import (
	"context"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

const (
	sinkEventRunFinished   = "RUN_FINISHED"
	sinkEventRunError      = "RUN_ERROR"
	sinkReadStatusInterval = time.Second
)

// EventSink 包在真实发射口外层：观测工具结果并补发状态快照，统一裁决收口帧唯一性，并按节流读回取消
type EventSink struct {
	mu           sync.Mutex
	next         adapter.Emitter
	run          *entity.AgentRun
	readStatus   func(ctx context.Context) (enum.RunStatus, error)
	cancel       context.CancelFunc
	now          func() time.Time
	lastRead     time.Time
	terminalSent bool
	cards        []*vo.ProgramCard
	dropped      []enum.Slot
}

var _ adapter.Emitter = (*EventSink)(nil)

// NewEventSink 构造事件观测层；now 用于注入时钟，readStatus 用于节流读回轮次状态
func NewEventSink(next adapter.Emitter, run *entity.AgentRun, readStatus func(context.Context) (enum.RunStatus, error), cancel context.CancelFunc, now func() time.Time) *EventSink {
	return &EventSink{
		next:       next,
		run:        run,
		readStatus: readStatus,
		cancel:     cancel,
		now:        now,
	}
}

// Emit 写帧：收口后拒绝再写，工具结果补发状态快照，每次成功写帧后节流读回轮次状态
func (s *EventSink) Emit(ctx context.Context, e vo.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.terminalSent {
		return errorx.ErrRunTerminal
	}

	switch e.Name() {
	case sinkEventRunFinished:
		status := s.run.Status
		if ev, ok := e.(*vo.RunFinished); ok {
			status = ev.Status
		}
		return s.emitTerminal(ctx, status, e)
	case sinkEventRunError:
		return s.emitTerminal(ctx, enum.RunStatusError, e)
	}

	if err := s.next.Emit(ctx, e); err != nil {
		return err
	}

	if ev, ok := e.(*vo.ToolResult); ok {
		if searched, ok := ev.Value.(*vo.SearchProgramsResult); ok && searched != nil {
			s.cards = searched.ProgramCards
			s.dropped = searched.DroppedConstraints
			snapshot := &vo.StateSnapshot{
				Status:             s.run.Status,
				ProgramCards:       s.cards,
				DroppedConstraints: s.dropped,
			}
			if err := s.next.Emit(ctx, snapshot); err != nil {
				return err
			}
		}
	}

	s.readBack(ctx)
	return nil
}

// emitTerminal 先补发终态快照再写收口帧，写入成功后锁定收口，终态帧后不再读回
func (s *EventSink) emitTerminal(ctx context.Context, status enum.RunStatus, frame vo.Event) error {
	snapshot := &vo.StateSnapshot{
		Status:             status,
		ProgramCards:       s.cards,
		DroppedConstraints: s.dropped,
	}
	if err := s.next.Emit(ctx, snapshot); err != nil {
		return err
	}
	if err := s.next.Emit(ctx, frame); err != nil {
		return err
	}
	s.terminalSent = true
	return nil
}

// readBack 至多每秒读回一次轮次状态，发现取消即中断本轮生成；读回失败只记日志
func (s *EventSink) readBack(ctx context.Context) {
	now := s.now()
	if now.Sub(s.lastRead) < sinkReadStatusInterval {
		return
	}
	s.lastRead = now

	status, err := s.readStatus(ctx)
	if err != nil {
		logx.Errorf("读回轮次 %s 状态失败: %v", s.run.RunId, err)
		return
	}
	if status == enum.RunStatusCancelled {
		s.cancel()
	}
}
