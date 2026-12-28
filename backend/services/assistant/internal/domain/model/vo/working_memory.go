package vo

import (
	"slices"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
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

// Clone 复制条件中的引用字段，避免外部改写会话快照
func (s *WorkingMemorySpec) Clone() *WorkingMemorySpec {
	if s == nil {
		return nil
	}
	clone := *s
	clone.Tags = utils.ClonePointers(s.Tags)
	clone.UnrestrictedKinds = slices.Clone(s.UnrestrictedKinds)
	return &clone
}

// Clone 复制工作记忆快照中的引用字段
func (m *WorkingMemory) Clone() *WorkingMemory {
	if m == nil {
		return nil
	}
	clone := *m
	clone.Spec = *m.Spec.Clone()
	clone.SearchedProgramIds = slices.Clone(m.SearchedProgramIds)
	return &clone
}
