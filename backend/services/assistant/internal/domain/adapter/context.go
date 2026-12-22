package adapter

import "context"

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

// ConversationContextFrom 从 ctx 取会话上下文，未命中返回 false
func ConversationContextFrom(ctx context.Context) (*ConversationContext, bool) {
	sc, ok := ctx.Value(conversationContextKey{}).(*ConversationContext)
	return sc, ok
}

type emitterContextKey struct{}

// WithEmitter 把本轮事件发射口写入 ctx
func WithEmitter(ctx context.Context, e Emitter) context.Context {
	return context.WithValue(ctx, emitterContextKey{}, e)
}

// EmitterFrom 从 ctx 取本轮发射口
func EmitterFrom(ctx context.Context) (Emitter, bool) {
	e, ok := ctx.Value(emitterContextKey{}).(Emitter)
	return e, ok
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

type workingMemorySessionContextKey struct{}

// WithWorkingMemorySession 把本轮工作记忆收集会话写入 ctx
func WithWorkingMemorySession(ctx context.Context, session *WorkingMemorySession) context.Context {
	return context.WithValue(ctx, workingMemorySessionContextKey{}, session)
}

// WorkingMemorySessionFrom 从 ctx 取本轮工作记忆收集会话，未命中返回 false
func WorkingMemorySessionFrom(ctx context.Context) (*WorkingMemorySession, bool) {
	session, ok := ctx.Value(workingMemorySessionContextKey{}).(*WorkingMemorySession)
	return session, ok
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
