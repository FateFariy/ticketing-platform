package adapter

import (
	"context"
	"reflect"
	"slices"
	"sync"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// ConversationContext 会话上下文；身份只从上下文取，不信任客户端入参
type ConversationContext struct {
	ConversationId string `json:"conversationId"`
	UserId         int64  `json:"userId"`
}

type conversationContextKey struct{}

// WithConversationContext 把会话上下文写入 ctx
func WithConversationContext(ctx context.Context, sc *ConversationContext) context.Context {
	return context.WithValue(ctx, conversationContextKey{}, sc)
}

// ConversationContextFrom 从 ctx 取会话上下文，未命中返回 nil
func ConversationContextFrom(ctx context.Context) *ConversationContext {
	sc, _ := ctx.Value(conversationContextKey{}).(*ConversationContext)
	return sc
}

type emitterContextKey struct{}

// WithEmitter 把本轮事件发射口写入 ctx
func WithEmitter(ctx context.Context, e Emitter) context.Context {
	return context.WithValue(ctx, emitterContextKey{}, e)
}

// EmitterFrom 从 ctx 取本轮发射口，未命中返回 nil
func EmitterFrom(ctx context.Context) Emitter {
	e, _ := ctx.Value(emitterContextKey{}).(Emitter)
	return e
}

type memoryBlockContextKey struct{}

// WithMemoryBlock 把本轮长期记忆注入块写入 ctx
func WithMemoryBlock(ctx context.Context, block string) context.Context {
	return context.WithValue(ctx, memoryBlockContextKey{}, block)
}

// MemoryBlockFrom 从 ctx 取长期记忆注入块，未命中返回空串
func MemoryBlockFrom(ctx context.Context) string {
	block, _ := ctx.Value(memoryBlockContextKey{}).(string)
	return block
}

// WorkingMemorySession 运行期工作记忆候选快照：互斥保护候选条件与已检索节目 ID，
// 仅在成功收口时由持有执行权的实例提交
type WorkingMemorySession struct {
	mu                 sync.Mutex
	initial            *vo.WorkingMemory     // Run 开始前加载的快照，用于判定候选是否变化
	conditions         *vo.WorkingMemorySpec // 最近一次普通检索的持久化条件候选
	searchedProgramIds []int64               // 会话累积的已检索节目 ID，保序去重
	searched           bool                  // 本轮是否发生过检索
}

// NewWorkingMemorySession 构造运行期工作记忆会话：以 Run 开始前加载的快照为初始内容
func NewWorkingMemorySession(initial *vo.WorkingMemory) *WorkingMemorySession {
	session := &WorkingMemorySession{searchedProgramIds: []int64{}}
	if initial != nil {
		session.initial = initial.Clone()
		session.conditions = &session.initial.Spec
		session.searchedProgramIds = utils.Distinct(session.initial.SearchedProgramIds)
	}
	return session
}

// WorkingMemory 返回 Run 开始前加载的工作记忆快照，供模型上下文注入；未命中返回 nil
func (s *WorkingMemorySession) WorkingMemory() *vo.WorkingMemory {
	return s.initial
}

// Record 记录一次检索最终展示的节目 ID 与持久化条件候选；相似推荐只累计 ID 时 conditions 传 nil。
// 返回截至本次调用的会话累积列表
func (s *WorkingMemorySession) Record(programIds []int64, conditions *vo.WorkingMemorySpec) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searched = true
	s.searchedProgramIds = utils.Distinct(append(s.searchedProgramIds, programIds...))
	if conditions != nil {
		s.conditions = conditions.Clone()
	}
	return s.searchedProgramIds
}

// CommitCandidate 返回成功收口时待提交的工作记忆；本轮无检索或候选相对初始快照无变化时返回 false
func (s *WorkingMemorySession) CommitCandidate(updatedAt string) (*vo.WorkingMemory, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.searched {
		return nil, false
	}
	var (
		initialSpec vo.WorkingMemorySpec
		initialIds  []int64
	)
	if s.initial != nil {
		initialSpec = s.initial.Spec
		initialIds = s.initial.SearchedProgramIds
	}
	effective := s.conditions
	if effective == nil && s.initial != nil {
		effective = &initialSpec
	}
	if effective == nil {
		return nil, false
	}
	// 相似推荐只累计 ID，条件沿用最近一次普通检索或初始快照；两者均无变化时不写存储
	if reflect.DeepEqual(*effective, initialSpec) && slices.Equal(s.searchedProgramIds, initialIds) {
		return nil, false
	}
	return &vo.WorkingMemory{
		Spec:               *effective,
		SearchedProgramIds: s.searchedProgramIds,
		UpdatedAt:          updatedAt,
	}, true
}

type workingMemorySessionContextKey struct{}

// WithWorkingMemorySession 把本轮工作记忆收集会话写入 ctx
func WithWorkingMemorySession(ctx context.Context, session *WorkingMemorySession) context.Context {
	return context.WithValue(ctx, workingMemorySessionContextKey{}, session)
}

// WorkingMemorySessionFrom 从 ctx 取本轮工作记忆收集会话，未命中返回 nil
func WorkingMemorySessionFrom(ctx context.Context) *WorkingMemorySession {
	session, _ := ctx.Value(workingMemorySessionContextKey{}).(*WorkingMemorySession)
	return session
}

type workingMemoryBlockContextKey struct{}

// WithWorkingMemoryBlock 把本轮工作记忆注入块写入 ctx
func WithWorkingMemoryBlock(ctx context.Context, block string) context.Context {
	return context.WithValue(ctx, workingMemoryBlockContextKey{}, block)
}

// WorkingMemoryBlockFrom 从 ctx 取工作记忆注入块，未命中返回空串
func WorkingMemoryBlockFrom(ctx context.Context) string {
	block, _ := ctx.Value(workingMemoryBlockContextKey{}).(string)
	return block
}
