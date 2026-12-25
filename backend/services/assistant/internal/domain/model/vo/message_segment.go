package vo

// MessageSegment 历史消息展示分段：文本段或节目卡片段
type MessageSegment struct {
	Type      string `json:"type"`                // text 或 card
	Text      string `json:"text,omitempty"`      // 文本段内容，仅 type=text 时有值
	ProgramId string `json:"programId,omitempty"` // 节目 ID 十进制字符串，仅 type=card 时有值
}
