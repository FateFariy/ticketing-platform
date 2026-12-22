package vo

import (
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// WorkingMemory 工作记忆的边界表示：时间与金额一律字符串，用于事件回传与会话缓存
type WorkingMemory struct {
	Spec               WorkingMemorySpec `json:"spec"`               // 生效条件
	SearchedProgramIds []int64           `json:"searchedProgramIds"` // 会话累积的已检索节目 ID
	UpdatedAt          string            `json:"updatedAt"`          // YYYY-MM-DD HH:mm:ss，UTC+8
}

// WorkingMemorySpec 工作记忆条件的边界字段，时间与金额均为字符串
type WorkingMemorySpec struct {
	Query             string          `json:"query,omitempty"`             // 自由文本检索词
	City              []string        `json:"city,omitempty"`              // 城市，可多个，任一命中即可
	Tags              []*TagCondition `json:"tags"`                        // nil 未指定，[] 明确不限
	DateFrom          string          `json:"dateFrom,omitempty"`          // YYYY-MM-DD HH:mm:ss，UTC+8
	DateTo            string          `json:"dateTo,omitempty"`            // YYYY-MM-DD HH:mm:ss，UTC+8
	PriceMax          string          `json:"priceMax,omitempty"`          // 元，十进制字符串
	UnrestrictedKinds []enum.TagKind  `json:"unrestrictedKinds,omitempty"` // 本轮显式不限的标签维度
}
