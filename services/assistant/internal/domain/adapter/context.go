package adapter

import "context"

// ConversationContext 会话上下文；身份只从上下文取，不信任客户端入参
type ConversationContext struct {
	ConversationId string `json:"conversationId"`
	UserId         string `json:"userId"`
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

// WithEmitter 把事件发射口写入 ctx
func WithEmitter(ctx context.Context, e Emitter) context.Context {
	return context.WithValue(ctx, emitterContextKey{}, e)
}

// EmitterFrom 从 ctx 取事件发射口，未命中返回 false
func EmitterFrom(ctx context.Context) (Emitter, bool) {
	e, ok := ctx.Value(emitterContextKey{}).(Emitter)
	return e, ok
}
