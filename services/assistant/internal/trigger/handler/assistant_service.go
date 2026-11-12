package handler

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/api"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/sse"
)

// AssistantService 实现 api.HTTPServer，串起身份、领域逻辑与 SSE 推流
type AssistantService struct {
	logic     logic.AssistantLogic
	heartbeat time.Duration
}

var _ api.HTTPServer = (*AssistantService)(nil)

// NewAssistantService 构造 HTTP 业务实现
func NewAssistantService(l logic.AssistantLogic) *AssistantService {
	return &AssistantService{logic: l, heartbeat: defaultHeartbeat}
}

// GetRun 查询单轮快照
func (s *AssistantService) GetRun(ctx context.Context, req *api.GetRunReq) (*api.RunResp, error) {
	userId, _ := IdentityFrom(ctx)
	if userId == "" {
		return nil, errorx.ErrIdentityRequired
	}
	run, err := s.logic.GetRun(ctx, userId, req.RunId)
	if err != nil {
		return nil, err
	}
	return toRunResp(run), nil
}

// CancelRun 取消运行中的单轮
func (s *AssistantService) CancelRun(ctx context.Context, req *api.CancelRunReq) (*api.RunResp, error) {
	userId, _ := IdentityFrom(ctx)
	if userId == "" {
		return nil, errorx.ErrIdentityRequired
	}
	run, err := s.logic.CancelRun(ctx, userId, req.RunId)
	if err != nil {
		return nil, err
	}
	return toRunResp(run), nil
}

// ListMessages 查询会话消息列表
func (s *AssistantService) ListMessages(ctx context.Context, req *api.MessagesReq) (*api.MessagesResp, error) {
	userId, _ := IdentityFrom(ctx)
	if userId == "" {
		return nil, errorx.ErrIdentityRequired
	}
	list, err := s.logic.ListMessages(ctx, userId, req.ConversationId, int(req.Limit))
	if err != nil {
		return nil, err
	}
	messages := utils.Map(list, func(message *entity.ConversationMessage) *api.MessageItem {
		return &api.MessageItem{
			MessageId: message.MessageId,
			Role:      message.Role,
			Content:   message.Content,
			CreatedAt: utils.FormatDateTime(message.CreatedAt),
		}
	})
	return &api.MessagesResp{Messages: messages}, nil
}

// toRunResp 把轮次实体转换为协议 DTO，未结束时 finishedAt 为空串
func toRunResp(run *entity.AgentRun) *api.RunResp {
	resp := &api.RunResp{
		RunId:          run.RunId,
		ConversationId: run.ConversationId,
		Status:         run.Status,
		FinalText:      utils.PointerOrDefault(run.FinalText, ""),
	}
	if run.FinishedAt != nil {
		resp.FinishedAt = utils.FormatDateTime(*run.FinishedAt)
	}
	return resp
}

const (
	defaultHeartbeat = 15 * time.Second // 空闲心跳间隔，防止代理/网关因无数据断开长连接
	heartbeatComment = "ping"           // SSE 注释行，客户端忽略且不计入事件
)

// RunStream POST /runs 的 SSE 裸流处理；参数已在 RunStreamHandler 解析，进入流前的错误仍走统一信封
func (s *AssistantService) RunStream(w http.ResponseWriter, r *http.Request, req *api.RunReq) {
	userId, _ := IdentityFrom(r.Context())
	if userId == "" {
		common.Error(w, errorx.ErrIdentityRequired)
		return
	}

	enc, err := sse.NewEncoder(w)
	if err != nil {
		common.Error(w, err)
		return
	}

	ctx := adapter.WithEmitter(r.Context(), newStreamEmitter(w, enc))
	stopHeartbeat := make(chan struct{})
	heartbeatDone := make(chan struct{})
	go func() {
		defer close(heartbeatDone)
		s.keepAlive(enc, stopHeartbeat)
	}()
	defer func() {
		close(stopHeartbeat)
		<-heartbeatDone
	}()

	if err = s.logic.Run(ctx, userId, req.ConversationId, req.Message); err != nil {
		if !enc.Started() {
			common.Error(w, err)
			return
		}
		logx.Errorf("assistant 推流中断: %v", err)
	}
}

// keepAlive 空闲超过心跳间隔时写 SSE 注释行保活；推流未开始或近期有数据则跳过
func (s *AssistantService) keepAlive(enc *sse.Encoder, stop <-chan struct{}) {
	ticker := time.NewTicker(s.heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if !enc.Started() || time.Since(enc.LastWriteAt()) < s.heartbeat {
				continue
			}
			if err := enc.WriteComment(heartbeatComment); err != nil {
				logx.Errorf("[assistant] SSE 心跳写入失败: %v", err)
				return
			}
		}
	}
}

// streamEmitter 把领域事件编码为 SSE 帧并写入响应；首个事件到达时才提交 SSE 响应头
type streamEmitter struct {
	w    http.ResponseWriter
	enc  *sse.Encoder
	once sync.Once
}

func newStreamEmitter(w http.ResponseWriter, enc *sse.Encoder) *streamEmitter {
	return &streamEmitter{w: w, enc: enc}
}

var _ adapter.Emitter = (*streamEmitter)(nil)

// Emit 首次调用写响应头与 200，随后把事件编码为一帧
func (e *streamEmitter) Emit(_ context.Context, event vo.Event) error {
	e.once.Do(func() {
		header := e.w.Header()
		header.Set("Content-Type", "text/event-stream; charset=utf-8")
		header.Set("Cache-Control", "no-cache")
		header.Set("Connection", "keep-alive")
		header.Set("X-Accel-Buffering", "no")
		e.w.WriteHeader(http.StatusOK)
	})
	return e.enc.WriteJSON(event.Name(), event)
}
