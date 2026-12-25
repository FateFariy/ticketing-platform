// Package entity 定义 assistant 域的持久化实体
package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// ConversationTurn 会话中的一轮问答，按创建时间排序
type ConversationTurn struct {
	TurnId         string            `gorm:"column:turn_id"`                       // 轮次 ID
	ConversationId string            `gorm:"column:conversation_id"`               // 所属会话 ID
	UserId         int64             `gorm:"column:user_id"`                       // 所属用户 ID
	Question       string            `gorm:"column:question"`                      // 用户提问
	Answer         string            `gorm:"column:answer"`                        // 助手回答，未成功收口时为空
	ProgramCards   []*vo.ProgramCard `gorm:"column:program_cards;serializer:json"` // 当轮节目卡快照，空切片表示无数据
	CardMarkers    []*vo.CardMarker  `gorm:"column:card_markers;serializer:json"`  // 卡片段插入位置，空切片表示无数据
	CreatedAt      time.Time         `gorm:"column:created_at"`                    // 创建时间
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
