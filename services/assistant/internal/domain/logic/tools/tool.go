// Package tools 定义 assistant 领域工具契约：强类型入参、双视图输出与错误降级约定
package tools

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// Tool 领域工具契约；I 为模型可见入参，O 为该工具的结构化模型视图
type Tool[I any, O any] interface {
	// Name 返回工具名，与模型发起调用时的函数名一致
	Name() string

	// Description 返回工具用途说明，供模型判断何时调用
	Description() string

	// Invoke 执行工具并返回双视图输出；工具不自行写事件帧，也不从入参读取用户身份
	Invoke(ctx context.Context, in *I) (*ToolOutput, error)
}

// ToolOutput 工具双视图：ModelView 回灌模型，Result 结构化下发前端
type ToolOutput struct {
	ModelView string               `json:"modelView"` // 模型可见文本
	Result    vo.ToolResultPayload `json:"result"`    // 结构化结果，随 tool.result 帧下发
}

// NewToolOutput 由结构化结果派生模型可见文本，保证两份视图恒出一源
func NewToolOutput(result vo.ToolResultPayload) (*ToolOutput, error) {
	if result == nil {
		return nil, errors.New("tools: 工具结果不能为空")
	}
	return NewToolOutputWithModel(result, result)
}

// NewToolOutputWithModel 以独立的模型视图构造双视图：事件侧保留完整载荷，模型侧只序列化传入的精简结构
func NewToolOutputWithModel(result vo.ToolResultPayload, modelView any) (*ToolOutput, error) {
	if result == nil {
		return nil, errors.New("tools: 工具结果不能为空")
	}
	if modelView == nil {
		return nil, errors.New("tools: 模型视图不能为空")
	}
	encoded, err := json.Marshal(modelView)
	if err != nil {
		return nil, err
	}
	return &ToolOutput{ModelView: string(encoded), Result: result}, nil
}

// conversationIdentity 从上下文取会话与用户标识，未注入时返回零值（仍可检索）
func conversationIdentity(ctx context.Context) (conversationId string, userId int64) {
	sc, ok := adapter.ConversationContextFrom(ctx)
	if !ok || sc == nil {
		return "", 0
	}
	return sc.ConversationId, sc.UserId
}
