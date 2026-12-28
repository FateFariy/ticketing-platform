package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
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
	userId, ok := auth.UserIdFrom(ctx)
	if !ok {
		return nil, errorx.ErrIdentityRequired
	}
	run, err := s.logic.GetRun(ctx, userId, req.RunId)
	if err != nil {
		return nil, err
	}
	return toRunResp(run), nil
}

// ListMessages 查询会话消息列表
func (s *AssistantService) ListMessages(ctx context.Context, req *api.MessagesReq) (*api.MessagesResp, error) {
	userId, ok := auth.UserIdFrom(ctx)
	if !ok {
		return nil, errorx.ErrIdentityRequired
	}
	list, err := s.logic.ListMessages(ctx, userId, int(req.Limit))
	if err != nil {
		return nil, err
	}
	return &api.MessagesResp{Messages: utils.Map(list, toMessagePairItem)}, nil
}

// ListPreferences 查询当前用户偏好列表，身份只取上下文，返回空数组而非 null
func (s *AssistantService) ListPreferences(ctx context.Context, req *api.PreferencesReq) (*api.PreferencesResp, error) {
	userId, ok := auth.UserIdFrom(ctx)
	if !ok {
		return nil, errorx.ErrIdentityRequired
	}
	list, err := s.logic.ListPreferences(ctx, userId, int(req.Limit))
	if err != nil {
		return nil, err
	}
	items := utils.Map(list, func(preference *entity.UserPreference) *api.PreferenceItem {
		return &api.PreferenceItem{
			PreferenceId: preference.PreferenceId,
			Slot:         string(preference.Slot),
			Value:        preference.Value,
			Polarity:     string(preference.Polarity),
			Schema:       string(preference.Schema),
			Content:      preference.Content,
			UpdatedAt:    utils.FormatDateTime(preference.UpdatedAt),
		}
	})
	return &api.PreferencesResp{Preferences: items}, nil
}

// DeletePreferences 按偏好 ID 与当前用户归属物理删除指定偏好，单条即传一个 ID，0 行视为幂等成功
func (s *AssistantService) DeletePreferences(ctx context.Context, req *api.DeletePreferencesReq) (*api.DeletePreferencesResp, error) {
	userId, ok := auth.UserIdFrom(ctx)
	if !ok {
		return nil, errorx.ErrIdentityRequired
	}
	deleted, err := s.logic.DeleteUserPreferences(ctx, userId, req.PreferenceIds...)
	if err != nil {
		return nil, err
	}
	return &api.DeletePreferencesResp{Deleted: deleted}, nil
}

// ClearPreferences 按身份上下文物理清空当前用户全部偏好，返回实际删除条数
func (s *AssistantService) ClearPreferences(ctx context.Context) (*api.DeletePreferencesResp, error) {
	return s.DeletePreferences(ctx, &api.DeletePreferencesReq{})
}

// toRunResp 把轮次实体转换为协议 DTO，未结束时 finishedAt 为空串
func toRunResp(run *entity.AgentRun) *api.RunResp {
	resp := &api.RunResp{
		RunId:     run.RunId,
		Status:    string(run.Status),
		FinalText: utils.PointerOrDefault(run.FinalText, ""),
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
	userId, ok := auth.UserIdFrom(r.Context())
	if !ok {
		common.Error(w, errorx.ErrIdentityRequired)
		return
	}

	enc, err := sse.NewEncoder(w)
	if err != nil {
		common.Error(w, err)
		return
	}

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

	if err = s.logic.Run(r.Context(), newStreamEmitter(w, enc), userId, req.Message); err != nil {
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

// toMessagePairItem 把轮次实体转为历史问答 DTO，按插入位置重建分段并保持空数组语义
func toMessagePairItem(turn *entity.ConversationTurn) *api.MessagePairItem {
	return &api.MessagePairItem{
		TurnId:       turn.TurnId,
		Question:     turn.Question,
		Answer:       turn.Answer,
		CreatedAt:    utils.FormatDateTime(turn.CreatedAt),
		ProgramCards: utils.Map(turn.ProgramCards, toProgramCardItem),
		ExecutionTrace: utils.Map(turn.ExecutionTrace, func(item *vo.ExecutionTraceItem) json.RawMessage {
			raw, _ := json.Marshal(item)
			return raw
		}),
		Segments: utils.Map(turn.MessageSegments(), func(segment *vo.MessageSegment) *api.MessageSegmentItem {
			return &api.MessageSegmentItem{
				Type:      segment.Type,
				Text:      segment.Text,
				ProgramId: segment.ProgramId,
			}
		}),
	}
}

// toProgramCardItem 把节目卡 VO 转为历史消息 DTO，价格以十进制字符串原样输出
func toProgramCardItem(card *vo.ProgramCard) *api.ProgramCardItem {
	item := &api.ProgramCardItem{
		ImageUrl: card.ImageUrl,
		DeepLink: card.DeepLink,
	}
	if card.ProgramCardBase != nil {
		item.ProgramId = strconv.FormatInt(card.ProgramId, 10)
		item.Title = card.Title
		item.Description = card.Description
		item.City = card.City
		item.Venue = card.Venue
		item.Genres = card.Genres
		item.ShowTime = card.ShowTime
		item.MinPrice = decimalString(card.MinPrice)
		item.MaxPrice = decimalString(card.MaxPrice)
		item.HasRemain = card.HasRemain
	}
	return item
}

// decimalString 返回十进制价格字符串，空指针返回空串
func decimalString(value *common.Decimal) string {
	if value == nil {
		return ""
	}
	return value.String()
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
	return e.enc.WriteJSON(event)
}
