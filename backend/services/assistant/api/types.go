// Package api 定义 assistant 服务的 HTTP 协议层 DTO、handler 工厂与路由
package api

import "encoding/json"

// RunReq 发起一轮对话请求，仅携带本轮用户提问文本，会话与运行标识由服务端生成
type RunReq struct {
	Message string `json:"message"`
}

// RunResp 轮次快照响应，finishedAt 未结束时为空字符串
type RunResp struct {
	RunId      string `json:"runId"`
	Status     string `json:"status"`
	FinalText  string `json:"finalText"`
	FinishedAt string `json:"finishedAt"`
}

// ProgramCardItem 历史消息中的节目卡快照，字段与 TOOL_CALL_RESULT.content.programCards 一致
type ProgramCardItem struct {
	ProgramId   string   `json:"programId"`   // 节目 ID 十进制字符串
	Title       string   `json:"title"`       // 标题
	Description string   `json:"description"` // 节目简介
	City        string   `json:"city"`        // 城市
	Venue       string   `json:"venue"`       // 场馆
	Genres      []string `json:"genres"`      // 类型集合
	ShowTime    string   `json:"showTime"`    // 演出时间
	MinPrice    string   `json:"minPrice"`    // 最低票价，十进制字符串
	MaxPrice    string   `json:"maxPrice"`    // 可见票档最高价，十进制字符串
	HasRemain   bool     `json:"hasRemain"`   // 是否有余量
	ImageUrl    string   `json:"imageUrl"`    // 节目海报图 URL
	DeepLink    string   `json:"deepLink"`    // 跳转深链
}

// MessageSegmentItem 历史消息展示分段：文本段或节目卡片段
type MessageSegmentItem struct {
	Type      string `json:"type"`                // text 或 card
	Text      string `json:"text,omitempty"`      // 文本段内容，仅 type=text 时有值
	ProgramId string `json:"programId,omitempty"` // 节目 ID 十进制字符串，仅 type=card 时有值
}

// MessagePairItem 会话中的一轮问答；answer 为空表示本轮未成功收口
type MessagePairItem struct {
	TurnId         string                `json:"turnId"`
	Question       string                `json:"question"`
	Answer         string                `json:"answer"`
	CreatedAt      string                `json:"createdAt"`
	ProgramCards   []*ProgramCardItem    `json:"programCards"`   // 当轮节目卡快照
	Segments       []*MessageSegmentItem `json:"segments"`       // 文本与卡片段交错序列
	ExecutionTrace []json.RawMessage     `json:"executionTrace"` // 按发生顺序排列的完整执行轨迹，由领域层 vo.ExecutionTraceItem 序列化
}

// MessagesResp 轮次列表响应
type MessagesResp struct {
	Messages []*MessagePairItem `json:"messages"`
}

// GetRunReq 查询单轮
type GetRunReq struct {
	RunId string `path:"runId"`
}

// MessagesReq 会话轮次列表，limit 按问答对轮数计
type MessagesReq struct {
	Limit int32 `form:"limit,default=20"`
}

// PreferenceItem 用户偏好条目，schema 为槽位族、content 为用户原话、updated_at 为更新时间
type PreferenceItem struct {
	PreferenceId string `json:"preferenceId"`
	Slot         string `json:"slot"`
	Value        string `json:"value"`
	Polarity     string `json:"polarity"`
	Schema       string `json:"schema"`
	Content      string `json:"content"`
	UpdatedAt    string `json:"updated_at"`
}

// PreferencesResp 偏好列表响应，无数据时返回空数组
type PreferencesResp struct {
	Preferences []*PreferenceItem `json:"preferences"`
}

// PreferencesReq 偏好列表查询，limit 默认 10、上限 50
type PreferencesReq struct {
	Limit int32 `form:"limit,default=10"`
}

// DeletePreferencesReq 按偏好 ID 批量删除，单条即传一个 ID，归属由身份上下文限定
type DeletePreferencesReq struct {
	PreferenceIds []string `json:"preferenceIds"`
}

// DeletePreferencesResp 偏好删除响应，deleted 为实际删除行数，0 表示目标均已不存在
type DeletePreferencesResp struct {
	Deleted int64 `json:"deleted"`
}
