// Package api 定义 assistant 服务的 HTTP 协议层 DTO、handler 工厂与路由
package api

import "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"

// RunReq 发起一轮对话请求
type RunReq struct {
	ConversationId string `json:"conversationId,optional"`
	Message        string `json:"message"`
}

// RunResp 轮次快照响应，finishedAt 未结束时为空字符串
type RunResp struct {
	RunId          string         `json:"runId"`
	ConversationId string         `json:"conversationId"`
	Status         enum.RunStatus `json:"status"`
	FinalText      string         `json:"finalText"`
	FinishedAt     string         `json:"finishedAt"`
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
