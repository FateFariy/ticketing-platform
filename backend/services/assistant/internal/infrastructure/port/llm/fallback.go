package llm

import (
	"context"
	"errors"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// fallbackModel 主模型失败时切换备模型
type fallbackModel struct {
	primary  model.BaseModel[*schema.Message]
	fallback model.BaseModel[*schema.Message]
}

// newFallbackModel 构造主备降级装饰器，备模型可为 nil
func newFallbackModel(primary, fallback model.BaseModel[*schema.Message]) *fallbackModel {
	return &fallbackModel{primary: primary, fallback: fallback}
}

// Generate ctx 已取消时直接返回，主模型非取消失败时改调备模型
func (m *fallbackModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	msg, err := m.primary.Generate(ctx, input, opts...)
	if err == nil || m.fallback == nil || errors.Is(err, context.Canceled) {
		return msg, err
	}
	return m.fallback.Generate(ctx, input, opts...)
}

// Stream ctx 已取消时直接返回，仅在建立流失败且非取消时降级，流中途错误不切换
func (m *fallbackModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stream, err := m.primary.Stream(ctx, input, opts...)
	if err == nil || m.fallback == nil || errors.Is(err, context.Canceled) {
		return stream, err
	}
	return m.fallback.Stream(ctx, input, opts...)
}

var _ model.BaseModel[*schema.Message] = (*fallbackModel)(nil)
