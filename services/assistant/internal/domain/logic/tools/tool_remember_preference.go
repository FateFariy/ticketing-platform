package tools

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	rememberPreferenceToolName = "remember_preference" // 工具名，与模型发起调用时的函数名一致
	maxPreferenceItems         = 10                    // 记忆工具单次最多处理的条目数，超出截断并标记
)

// RememberPreferenceItem 单条记忆条目：槽位决定极性，value 为具体名称
type RememberPreferenceItem struct {
	Slot  string `json:"slot" jsonschema_description:"记忆槽位，只能是 genre_prefer / genre_avoid / venue_prefer / venue_avoid / artist_prefer / artist_avoid"`
	Value string `json:"value" jsonschema_description:"具体的类型、场馆或艺人名称，不带修饰词"`
}

// RememberPreferenceInput remember_preference 的模型可见入参，一次可传多条
type RememberPreferenceInput struct {
	Items []*RememberPreferenceItem `json:"items" jsonschema_description:"长期偏好条目，一次调用可传多条，单次最多 10 条"`
}

// RememberPreferenceOutput 模型可见视图：逐项写入结果与截断标记
type RememberPreferenceOutput struct {
	Items     []*vo.RememberPreferenceItemResult `json:"items"`     // 与入参同序的逐项结果
	Truncated bool                               `json:"truncated"` // 超出单次上限被丢弃
}

// RememberPreferenceTool 记住长期偏好：服务端完成槽位白名单、归一、消解与落库
type RememberPreferenceTool struct {
	writer memory.PreferenceWriter
}

var _ Tool[RememberPreferenceInput, RememberPreferenceOutput] = (*RememberPreferenceTool)(nil)

// NewRememberPreferenceTool 构造记忆写入工具；缺失关键依赖属于装配期错误
func NewRememberPreferenceTool(writer memory.PreferenceWriter) *RememberPreferenceTool {
	return &RememberPreferenceTool{writer: writer}
}

// Name 返回工具名
func (t *RememberPreferenceTool) Name() string {
	return rememberPreferenceToolName
}

// Description 返回工具用途说明与写入判据：只写习惯性正向与持续性负向偏好，其余表述不调用
func (t *RememberPreferenceTool) Description() string {
	return `记住长期偏好：仅当用户表达习惯性正向（例如我平时只看话剧）或持续性负向（例如我讨厌恐怖、以后都别推荐）偏好时调用；
items 一次可传多条，每条含 slot 与 value，slot 只能是 genre_prefer / genre_avoid / venue_prefer / venue_avoid / artist_prefer / artist_avoid，单次最多 10 条。
疑问、单场演出意图、本轮临时条件、条件假设、中性容忍、非本人主体与预算表述一律不调用。
逐项返回 written，未写入时 reason 为 invalid_slot（槽位非法）、not_matched（正向偏好取值在节目目录中无规范候选）或 write_failed（归一查询不可用或落库失败）；结果中的 value 是归一后实际写入的规范值。`
}

// Invoke 执行批量写入：槽位越界只标记该项失败，逐项返回写入结果，工具整体不报错
func (t *RememberPreferenceTool) Invoke(ctx context.Context, in *RememberPreferenceInput) (*ToolOutput, error) {
	if in == nil || len(in.Items) == 0 {
		return nil, common.ErrInvalidParam
	}
	items := in.Items
	truncated := len(items) > maxPreferenceItems
	if truncated {
		items = items[:maxPreferenceItems]
	}
	drafts := make([]*memory.PreferenceDraft, 0, len(items))
	for _, item := range items {
		draft := &memory.PreferenceDraft{}
		if item != nil {
			slot := enum.Slot(utils.Trim(item.Slot))
			polarity, _ := slot.Polarity()
			draft.Slot = slot
			draft.Value = item.Value
			draft.Polarity = polarity
		}
		drafts = append(drafts, draft)
	}
	_, userId := conversationIdentity(ctx)
	results := t.writer.Write(ctx, userId, drafts)
	payload := &vo.RememberPreferenceResult{
		ToolPayload: vo.ToolPayload{Tool: rememberPreferenceToolName},
		Items:       make([]*vo.RememberPreferenceItemResult, 0, len(results)),
		Truncated:   truncated,
	}
	for _, result := range results {
		payload.Items = append(payload.Items, &vo.RememberPreferenceItemResult{
			Slot:    string(result.Slot),
			Value:   result.Value,
			Written: result.Written,
			Reason:  result.Reason,
		})
	}
	view := &RememberPreferenceOutput{Items: payload.Items, Truncated: payload.Truncated}
	return NewToolOutputWithModel(payload, view)
}
