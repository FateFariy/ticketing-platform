package vo

import "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"

// FilteredOutCard 过滤明细：节目级原因不填 categoryId/showTimeId，票档级原因不填 dim
type FilteredOutCard struct {
	ProgramId   int64             `json:"programId"`            // 节目 ID
	ProgramName string            `json:"programName"`          // 节目名
	CategoryId  int64             `json:"categoryId,omitempty"` // 票档 ID
	ShowTimeId  int64             `json:"showTimeId,omitempty"` // 场次 ID
	Reason      enum.FilterReason `json:"reason"`               // 原因码
	Dim         enum.TagKind      `json:"dim,omitempty"`        // 标签维度，仅标签类原因
	Value       string            `json:"value,omitempty"`      // 标签取值，仅标签类原因
}
