package vo

import (
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// ToolPayload 工具结果载荷基类型：封装工具名，供各工具结果载荷内嵌
type ToolPayload struct {
	Tool string `json:"tool"` // 工具名，与模型发起调用时的函数名一致
}

// ToolName 返回内嵌的工具名
func (p ToolPayload) ToolName() string { return p.Tool }

// ToolResultPayload 工具结果载荷：每个工具只声明本工具会产生的字段，随 TOOL_CALL_RESULT 帧下发；
// 模型上下文只接收工具的精简输出视图，不直接消费本载荷
type ToolResultPayload interface {
	// ToolName 返回工具名，与 value.tool 同源
	ToolName() string
}

// SearchProgramsResult 检索工具的结果载荷：节目卡、供给调节事实与生效条件
type SearchProgramsResult struct {
	ToolPayload
	ProgramCards       []*ProgramCard `json:"programCards"`            // 节目卡，无命中时为空数组
	WorkingMemory      *WorkingMemory `json:"workingMemory,omitempty"` // 本轮工作记忆
	RankReasons        []*RankReason  `json:"rankReasons,omitempty"`   // 排序解释，与节目卡同序
	Relaxation         *Relaxation    `json:"relaxation"`              // 本轮供给调节结果，未触发调节时 steps 为空数组
	DroppedConstraints []enum.Slot    `json:"droppedConstraints"`      // 本轮被丢弃的约束槽位，无丢弃时为空数组
}

// ProgramDetailResult 节目详情工具的结果载荷：只携带工具名，详情只走模型视图
type ProgramDetailResult struct {
	ToolPayload
}

// RememberPreferenceItemResult 记忆写入的单条结果
type RememberPreferenceItemResult struct {
	Slot    string `json:"slot"`             // 偏好槽位
	Value   string `json:"value"`            // 偏好取值
	Written bool   `json:"written"`          // 该条是否写入成功，未写入也必须下发
	Reason  string `json:"reason,omitempty"` // 失败原因：invalid_slot / not_matched / write_failed
}

// RememberPreferenceResult 记忆写入工具的结果载荷：条目数组与截断标记
type RememberPreferenceResult struct {
	ToolPayload
	Items     []*RememberPreferenceItemResult `json:"items"`     // 逐项写入结果，与入参顺序一致
	Truncated bool                            `json:"truncated"` // 超出单次上限被丢弃
}

// ForgetPreferenceItemResult 遗忘的单条结果
type ForgetPreferenceItemResult struct {
	Slot         string `json:"slot"`                   // 偏好槽位
	Value        string `json:"value,omitempty"`        // 请求取值，清空整槽时为空
	Deleted      int64  `json:"deleted"`                // 删除条数，删除 0 行也必须下发
	MatchedValue string `json:"matchedValue,omitempty"` // 唯一包含命中时实际删除的库中取值
	Ambiguous    bool   `json:"ambiguous,omitempty"`    // 槽族内多命中，本次未删除
	Reason       string `json:"reason,omitempty"`       // 失败原因：invalid_slot / delete_failed
}

// ForgetPreferenceResult 遗忘工具的结果载荷：条目数组与截断标记
type ForgetPreferenceResult struct {
	ToolPayload
	Items     []*ForgetPreferenceItemResult `json:"items"`     // 逐项删除结果，与入参顺序一致
	Truncated bool                          `json:"truncated"` // 超出单次上限被丢弃
}

// ToolFailure 工具失败载荷：只携带工具名与原始错误信息
type ToolFailure struct {
	ToolPayload
	Error string `json:"error"` // 工具错误文本
}
