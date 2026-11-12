package vo

import "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"

// ToolResultMessage 工具结果视图，随 tool.result 事件下发；
// 当前为最小集，A4~A6 按工具语义继续扩展字段
type ToolResultMessage struct {
	Tool         string         `json:"tool"`
	Error        string         `json:"error,omitempty"`
	ProgramCards []*ProgramCard `json:"programCards,omitempty"`
	MissingSlots []enum.Slot    `json:"missingSlots,omitempty"`
}
