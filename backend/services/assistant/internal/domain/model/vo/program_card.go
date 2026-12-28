package vo

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// ProgramCardBase 节目卡共用事实：事件卡与模型卡共享的字段与语义
type ProgramCardBase struct {
	ProgramId   int64           `json:"programId,string"`
	Title       string          `json:"title"`
	Description string          `json:"description"` // 节目简介，按 rune 截断至 100 字
	City        string          `json:"city"`
	Venue       string          `json:"venue"`
	Genres      []string        `json:"genres"`   // 类型集合，无类型时为空数组
	ShowTime    string          `json:"showTime"` // 演出时间，格式 YYYY-MM-DD HH:mm:ss，UTC+8
	MinPrice    *common.Decimal `json:"minPrice"` // 最低票价，单位为元
	MaxPrice    *common.Decimal `json:"maxPrice"` // 可见票档最高价，单位为元
	HasRemain   bool            `json:"hasRemain"`
}

// CardMarker 历史轮次中卡片段的插入位置：Offset 为干净回答文本的 rune 计数偏移
type CardMarker struct {
	ProgramId string `json:"programId"` // 节目 ID 十进制字符串
	Offset    int    `json:"offset"`    // 干净回答文本中的 rune 偏移
}

// ProgramCard 事件卡：随 TOOL_CALL_RESULT 下发前端的精简视图
type ProgramCard struct {
	*ProgramCardBase
	ImageUrl string `json:"imageUrl"` // 节目海报图 URL
	DeepLink string `json:"deepLink"`
}

// ModelProgramCard 模型卡：回灌模型的节目视图，在共用事实上追加艺人集合与内联推荐理由
type ModelProgramCard struct {
	*ProgramCardBase
	Artists          []string               `json:"artists"`          // 艺人集合，无艺人时为空数组
	RecommendSignals []enum.RecommendSignal `json:"recommendSignals"` // 命中的推荐理由标签，无偏好证据时为空数组
}
