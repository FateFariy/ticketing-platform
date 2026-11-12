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

// MessageItem 会话消息
type MessageItem struct {
	MessageId string `json:"messageId"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt"`
}

// MessagesResp 消息列表响应
type MessagesResp struct {
	Messages []*MessageItem `json:"messages"`
}

// GetRunReq 查询单轮
type GetRunReq struct {
	RunId string `path:"runId"`
}

// CancelRunReq 取消单轮
type CancelRunReq struct {
	RunId string `path:"runId"`
}

// MessagesReq 会话消息列表
type MessagesReq struct {
	ConversationId string `path:"conversationId"`
	Limit          int32  `form:"limit,default=20"`
}
