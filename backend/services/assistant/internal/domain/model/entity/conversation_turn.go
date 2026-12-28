// Package entity 定义 assistant 域的持久化实体
package entity

import (
	"strconv"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// ConversationTurn 会话中的一轮问答，按创建时间排序
type ConversationTurn struct {
	TurnId         string                   `gorm:"column:turn_id"`                         // 轮次 ID
	ConversationId string                   `gorm:"column:conversation_id"`                 // 所属会话 ID
	UserId         int64                    `gorm:"column:user_id"`                         // 所属用户 ID
	Question       string                   `gorm:"column:question"`                        // 用户提问
	Answer         string                   `gorm:"column:answer"`                          // 助手回答，未成功收口时为空
	ProgramCards   []*vo.ProgramCard        `gorm:"column:program_cards;serializer:json"`   // 当轮节目卡快照，空切片表示无数据
	CardMarkers    []*vo.CardMarker         `gorm:"column:card_markers;serializer:json"`    // 卡片段插入位置，空切片表示无数据
	ExecutionTrace []*vo.ExecutionTraceItem `gorm:"column:execution_trace;serializer:json"` // 当轮执行轨迹，空切片表示无数据
	CreatedAt      time.Time                `gorm:"column:created_at"`                      // 创建时间
}

// KeepMarkedCards 按卡片段引用的节目 ID 收敛节目卡快照；无有效标记时保留原快照以兼容文末回退
func (t *ConversationTurn) KeepMarkedCards() {
	marked := utils.MapBy(t.CardMarkers, func(marker *vo.CardMarker) (string, struct{}) {
		return marker.ProgramId, struct{}{}
	})
	if len(marked) == 0 {
		return
	}
	t.ProgramCards = utils.Filter(t.ProgramCards, func(card *vo.ProgramCard) bool {
		if card == nil || card.ProgramCardBase == nil {
			return false
		}
		_, ok := marked[strconv.FormatInt(card.ProgramId, 10)]
		return ok
	})
}

// MessageSegments 按卡片段插入位置把干净回答文本与卡片段交错重建为展示分段
func (t *ConversationTurn) MessageSegments() []*vo.MessageSegment {
	runes := []rune(t.Answer)
	segments := make([]*vo.MessageSegment, 0, len(t.CardMarkers)*2+1)
	cursor := 0
	for _, marker := range t.CardMarkers {
		if marker == nil || marker.ProgramId == "" {
			continue
		}
		offset := max(marker.Offset, cursor)
		offset = min(offset, len(runes))
		if text := string(runes[cursor:offset]); text != "" {
			segments = append(segments, &vo.MessageSegment{Type: "text", Text: text})
		}
		segments = append(segments, &vo.MessageSegment{Type: "card", ProgramId: marker.ProgramId})
		cursor = offset
	}
	if rest := string(runes[cursor:]); rest != "" || len(segments) == 0 {
		segments = append(segments, &vo.MessageSegment{Type: "text", Text: rest})
	}
	return segments
}

// ToMessagePair 将本轮问答转换为注入模型的历史问答对，携带创建时间标注与节目卡片引用
func (t *ConversationTurn) ToMessagePair() *vo.MessagePair {
	return &vo.MessagePair{
		User:      t.Question,
		Assistant: t.Answer,
		CreatedAt: utils.FormatDateTime(t.CreatedAt),
		ProgramRefs: utils.Map(t.ProgramCards, func(card *vo.ProgramCard) *vo.ProgramRef {
			return &vo.ProgramRef{
				ProgramId: strconv.FormatInt(card.ProgramId, 10),
				Title:     card.Title,
			}
		}),
	}
}
