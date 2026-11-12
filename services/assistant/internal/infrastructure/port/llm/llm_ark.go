package llm

import (
	"context"

	ark "github.com/cloudwego/eino-ext/components/model/ark"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	arkmodel "github.com/volcengine/volcengine-go-sdk/service/arkruntime/model"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
)

// newArkChatModel 以火山方舟协议构造指定模型名的客户端
func newArkChatModel(ctx context.Context, c *config.LLMConf, modelName string) (model.BaseModel[*schema.Message], error) {
	cfg := &ark.ChatModelConfig{
		APIKey:      c.APIKey,
		BaseURL:     c.BaseURL,
		Model:       modelName,
		Temperature: c.Temperature,
		TopP:        c.TopP,
		MaxTokens:   utils.Pointer(c.MaxTokens),
		Thinking:    thinkingOf(c.Think),
	}
	if c.Timeout > 0 {
		timeout := c.Timeout
		cfg.Timeout = &timeout
	}
	return ark.NewChatModel(ctx, cfg)
}

// thinkingOf 把深度思考开关映射为方舟的思考模式，未配置时保持供应方缺省
func thinkingOf(think *bool) *arkmodel.Thinking {
	if think == nil {
		return nil
	}
	thinkingType := arkmodel.ThinkingTypeDisabled
	if *think {
		thinkingType = arkmodel.ThinkingTypeEnabled
	}
	return &arkmodel.Thinking{Type: thinkingType}
}
