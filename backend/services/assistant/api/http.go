package api

import (
	"context"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// HTTPServer assistant 服务 HTTP 接入层接口
type HTTPServer interface {
	// GetRun 查询单轮快照
	GetRun(ctx context.Context, req *GetRunReq) (*RunResp, error)

	// CancelRun 取消运行中的单轮
	CancelRun(ctx context.Context, req *CancelRunReq) (*RunResp, error)

	// ListMessages 查询会话消息列表
	ListMessages(ctx context.Context, req *MessagesReq) (*MessagesResp, error)

	// ListConversations 按身份上下文查询当前用户会话列表
	ListConversations(ctx context.Context, req *ConversationsReq) (*ConversationsResp, error)

	// ListPreferences 查询当前用户偏好列表
	ListPreferences(ctx context.Context, req *PreferencesReq) (*PreferencesResp, error)

	// DeletePreferences 按偏好 ID 与用户归属物理删除指定偏好
	DeletePreferences(ctx context.Context, req *DeletePreferencesReq) (*DeletePreferencesResp, error)

	// ClearPreferences 按身份上下文物理清空当前用户全部偏好
	ClearPreferences(ctx context.Context) (*DeletePreferencesResp, error)

	// RunStream SSE 裸流；入参已在 RunStreamHandler 解析，进入流前的错误仍回退统一信封
	RunStream(w http.ResponseWriter, r *http.Request, req *RunReq)
}

// GetRunHandler GET /runs/:runId —— 单轮快照
func GetRunHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.GetRun)
}

// CancelRunHandler POST /runs/:runId/cancel —— 取消单轮
func CancelRunHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.CancelRun)
}

// ListMessagesHandler GET /conversations/:conversationId/messages —— 会话消息列表
func ListMessagesHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.ListMessages)
}

// ListConversationsHandler GET /conversations —— 当前用户会话列表
func ListConversationsHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.ListConversations)
}

// ListPreferencesHandler GET /preferences —— 当前用户偏好列表
func ListPreferencesHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.ListPreferences)
}

// DeletePreferencesHandler DELETE /preferences/batch —— 按 ID 批量删除偏好
func DeletePreferencesHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.DeletePreferences)
}

// ClearPreferencesHandler DELETE /preferences —— 清空当前用户全部偏好
func ClearPreferencesHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindNoReqHandler(srv.ClearPreferences)
}

// RunStreamHandler POST /runs —— SSE 裸流（与 XxxHandler 同构，由 RegisterHandlers 挂载）
// 在此完成参数解析，解析失败直接回退统一信封，不进入流式逻辑
func RunStreamHandler(srv HTTPServer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req RunReq
		if err := httpx.Parse(r, &req); err != nil {
			common.Response(w, nil, common.ErrInvalidParam.Wrap(err))
			return
		}
		srv.RunStream(w, r, &req)
	}
}
