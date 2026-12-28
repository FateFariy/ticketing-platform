package llm

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
)

// newOpenAIChatModel 以 OpenAI 兼容协议构造指定模型名的客户端
func newOpenAIChatModel(ctx context.Context, c *config.LLMConf, modelName string) (model.BaseModel[*schema.Message], error) {
	return openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:              c.APIKey,
		BaseURL:             c.BaseURL,
		Model:               modelName,
		Timeout:             c.Timeout,
		Temperature:         c.Temperature,
		TopP:                c.TopP,
		MaxCompletionTokens: intPtrOf(c.MaxTokens),
		ExtraFields:         thinkingExtraFields(c.Think),
	})
}

// thinkingExtraFields 把深度思考开关透传为 OpenAI 兼容协议的扩展字段，未配置时不下发
func thinkingExtraFields(think *bool) map[string]any {
	if think == nil {
		return nil
	}
	return map[string]any{"enable_thinking": *think}
}
