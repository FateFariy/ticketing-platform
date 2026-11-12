// Package llm 提供对话模型的出站治理适配：多供应商构造、采样参数透传、熔断与主备降级
package llm

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
)

const (
	providerOpenAI  = "openai" // OpenAI 兼容协议供应商
	providerArk     = "ark"    // 火山方舟供应商
	maxTemperature  = 2        // 采样温度上限
	maxOutputTokens = 65536    // 单次输出 token 上限
)

// NewChatModel 按配置构造治理链后的对话模型，链路为 Fallback(CircuitBreaker(主模型), 备模型)
func NewChatModel(ctx context.Context, c config.LLMConf) (model.BaseModel[*schema.Message], error) {
	if err := validateLLMConf(&c); err != nil {
		return nil, err
	}

	primary, err := newProviderModel(ctx, &c, c.Model)
	if err != nil {
		return nil, fmt.Errorf("构造主模型 %s: %w", c.Model, err)
	}

	var fallback model.BaseModel[*schema.Message]
	if c.FallbackModel != "" {
		fallbackBase, err := newProviderModel(ctx, &c, c.FallbackModel)
		if err != nil {
			return nil, fmt.Errorf("构造备模型 %s: %w", c.FallbackModel, err)
		}
		fallback = fallbackBase
	}

	chain := newFallbackModel(
		newCircuitBreakerModel(primary, c.Model),
		fallback,
	)
	return chain, nil
}

// newProviderModel 按供应商构造指定模型名的对话模型
func newProviderModel(ctx context.Context, c *config.LLMConf, modelName string) (model.BaseModel[*schema.Message], error) {
	switch c.Provider {
	case providerOpenAI:
		return newOpenAIChatModel(ctx, c, modelName)
	case providerArk:
		return newArkChatModel(ctx, c, modelName)
	default:
		return nil, fmt.Errorf("不支持的模型供应商 %q，仅支持 %s 与 %s", c.Provider, providerOpenAI, providerArk)
	}
}

// validateLLMConf 校验启动期必需配置与采样参数取值，缺失或越界直接拒绝启动
func validateLLMConf(c *config.LLMConf) error {
	switch c.Provider {
	case providerOpenAI:
		if c.BaseURL == "" {
			return fmt.Errorf("模型配置缺少 baseURL")
		}
	case providerArk:
	default:
		return fmt.Errorf("不支持的模型供应商 %q，仅支持 %s 与 %s", c.Provider, providerOpenAI, providerArk)
	}
	if c.Model == "" {
		return fmt.Errorf("模型配置缺少 model")
	}
	if c.APIKey == "" {
		return fmt.Errorf("模型配置缺少 apiKey")
	}
	if c.Temperature != nil && (*c.Temperature < 0 || *c.Temperature > maxTemperature) {
		return fmt.Errorf("模型配置 temperature 超出范围 [0, %d]", maxTemperature)
	}
	if c.TopP != nil && (*c.TopP < 0 || *c.TopP > 1) {
		return fmt.Errorf("模型配置 topP 超出范围 [0, 1]")
	}
	if c.MaxTokens < 0 || c.MaxTokens > maxOutputTokens {
		return fmt.Errorf("模型配置 maxTokens 超出范围 [0, %d]", maxOutputTokens)
	}
	return nil
}

// intPtrOf 把非正数视为未配置并返回 nil，供组件区分「不下发」与「显式下发」
func intPtrOf(value int) *int {
	if value <= 0 {
		return nil
	}
	return &value
}
