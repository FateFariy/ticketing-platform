// Package api 定义 assistant 服务的 HTTP 协议层 DTO、handler 工厂与路由
package api

// RunReq 发起一轮对话请求
type RunReq struct {
	ConversationId string `json:"conversationId,optional"`
	Message        string `json:"message"`
}

// RunResp 轮次快照响应，finishedAt 未结束时为空字符串
type RunResp struct {
	RunId          string `json:"runId"`
	ConversationId string `json:"conversationId"`
	Status         string `json:"status"`
	FinalText      string `json:"finalText"`
	FinishedAt     string `json:"finishedAt"`
}

// MessagePairItem 会话中的一轮问答；answer 为空表示本轮未成功收口
type MessagePairItem struct {
	TurnId    string `json:"turnId"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	CreatedAt string `json:"createdAt"`
}

// MessagesResp 轮次列表响应
type MessagesResp struct {
	Messages []*MessagePairItem `json:"messages"`
}

// GetRunReq 查询单轮
type GetRunReq struct {
	RunId string `path:"runId"`
}

// CancelRunReq 取消单轮
type CancelRunReq struct {
	RunId string `path:"runId"`
}

// MessagesReq 会话轮次列表，limit 按问答对轮数计
type MessagesReq struct {
	ConversationId string `path:"conversationId"`
	Limit          int32  `form:"limit,default=20"`
}

// PreferenceItem 用户偏好条目
type PreferenceItem struct {
	PreferenceId string `json:"preferenceId"`
	Slot         string `json:"slot"`
	Value        string `json:"value"`
	Polarity     string `json:"polarity"`
}

// PreferencesResp 偏好列表响应，无数据时返回空数组
type PreferencesResp struct {
	Preferences []*PreferenceItem `json:"preferences"`
}

// PreferencesReq 偏好列表查询，limit 默认 10、上限 50
type PreferencesReq struct {
	Limit int32 `form:"limit,default=10"`
}

// DeletePreferenceReq 按偏好 ID 删除单条偏好，归属由身份上下文限定
type DeletePreferenceReq struct {
	PreferenceId string `path:"preferenceId"`
}

// DeletePreferenceResp 删除偏好响应，deleted 为实际删除行数，0 表示目标已不存在
type DeletePreferenceResp struct {
	Deleted int64 `json:"deleted"`
}
