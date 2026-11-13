package vo

import "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"

// ToolResultMessage 工具结果事件视图：前端、评测与日志读同一份全量事实，随 tool.result 帧下发；
// 模型上下文只接收工具的精简输出视图，不直接消费本结构
type ToolResultMessage struct {
	Tool               string             `json:"tool"`                         // 工具名
	Error              string             `json:"error,omitempty"`              // 工具错误文本
	ProgramCards       []*ProgramCard     `json:"programCards,omitempty"`       // 节目卡
	FilteredOut        []*FilteredOutCard `json:"filteredOut,omitempty"`        // 过滤明细，事件侧不截断
	AppliedSpec        *AppliedSpec       `json:"appliedSpec,omitempty"`        // 本轮生效条件
	RankReasons        []*RankReason      `json:"rankReasons,omitempty"`        // 排序解释，与节目卡同序
	Relaxed            []string           `json:"relaxed,omitempty"`            // 已实际应用的放宽维度
	Categories         []*CategoryBrief   `json:"categories,omitempty"`         // 详情票档
	Remain             *RemainView        `json:"remain,omitempty"`             // 实时余量
	Slot               string             `json:"slot,omitempty"`               // 偏好槽位
	Deleted            int64              `json:"deleted,omitempty"`            // 删除条数
	DroppedConstraints []enum.Slot        `json:"droppedConstraints,omitempty"` // 本轮被丢弃的约束槽位
	Normalized         *bool              `json:"normalized,omitempty"`         // nil 未归一；false 归一失败保留原词
}

// CategoryBrief 详情票档的边界表示，时间与金额为字符串
type CategoryBrief struct {
	CategoryId    int64  `json:"categoryId"`    // 票档 ID
	ShowTimeId    int64  `json:"showTimeId"`    // 所属场次 ID
	Name          string `json:"name"`          // 票档名
	Price         string `json:"price"`         // 单价（元，十进制字符串）
	SaleStartTime string `json:"saleStartTime"` // 开售时间，YYYY-MM-DD HH:mm:ss，UTC+8
	HasRemain     bool   `json:"hasRemain"`     // 是否仍有余量
	DeepLink      string `json:"deepLink"`      // 跳转深链
}

// RemainView 实时余量的边界表示
type RemainView struct {
	ProgramId  int64 `json:"programId"`  // 节目 ID
	CategoryId int64 `json:"categoryId"` // 票档 ID
	Remain     int64 `json:"remain"`     // 实时余量
}
