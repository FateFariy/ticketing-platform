package tools

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

const forgetPreferenceToolName = "forget_preference" // 工具名，与模型发起调用时的函数名一致

// ForgetPreferenceItem 单条遗忘条目：value 留空表示清空该槽位
type ForgetPreferenceItem struct {
	Slot  string `json:"slot" jsonschema_description:"记忆槽位，只能是 genre_prefer / genre_avoid / venue_prefer / venue_avoid / artist_prefer / artist_avoid"`
	Value string `json:"value,omitempty" jsonschema_description:"要遗忘的取值，留空表示清空整个槽位"`
}

// ForgetPreferenceInput forget_preference 的模型可见入参，一次可传多条
type ForgetPreferenceInput struct {
	Items []*ForgetPreferenceItem `json:"items" jsonschema_description:"待遗忘条目，一次调用可传多条，单次最多 10 条"`
}

// ForgetPreferenceModelView 模型可见视图：逐项删除结果与截断标记
type ForgetPreferenceModelView struct {
	Items     []*vo.ForgetPreferenceItemResult `json:"items"`     // 与入参同序的逐项结果
	Truncated bool                             `json:"truncated"` // 超出单次上限被丢弃
}

// ForgetPreferenceTool 按槽位与取值遗忘长期偏好：取值为空清空整槽，删除 0 行按成功处理
type ForgetPreferenceTool struct {
	writer memory.PreferenceWriter
}

var _ Tool[ForgetPreferenceInput, ForgetPreferenceModelView] = (*ForgetPreferenceTool)(nil)

// NewForgetPreferenceTool 构造遗忘工具；缺失关键依赖属于装配期错误
func NewForgetPreferenceTool(writer memory.PreferenceWriter) *ForgetPreferenceTool {
	return &ForgetPreferenceTool{writer: writer}
}

// Name 返回工具名
func (t *ForgetPreferenceTool) Name() string { return forgetPreferenceToolName }

// Description 返回工具用途说明：批量按槽位与取值删除，slot 只接受六个记忆槽位
func (t *ForgetPreferenceTool) Description() string {
	return `遗忘长期偏好：items 一次可传多条，每条含 slot 与可空 value，按槽位与取值删除，value 留空表示清空该槽位；
slot 只接受 genre_prefer、genre_avoid、artist_prefer、artist_avoid、venue_prefer、venue_avoid，单次最多 10 条。
逐项返回 deleted，matchedValue 表示实际删除的库中取值，ambiguous 表示匹配到多条、本次未删除。`
}

// Invoke 执行批量遗忘：items 为空返回 6007，单项槽位非法只标记该项失败并逐项返回删除条数；整调用失败原样上抛
func (t *ForgetPreferenceTool) Invoke(ctx context.Context, in *ForgetPreferenceInput) (*ToolOutput, error) {
	if len(in.Items) == 0 {
		return nil, errorx.ErrSlotRequired
	}
	truncated := len(in.Items) > maxPreferenceItems
	drafts := utils.Map(utils.Limit(in.Items, maxPreferenceItems), func(item *ForgetPreferenceItem) *memory.PreferenceDraft {
		return &memory.PreferenceDraft{
			Slot:  enum.Slot(utils.Trim(item.Slot)),
			Value: utils.Trim(item.Value),
		}
	})
	_, userId := conversationIdentity(ctx)
	results, err := t.writer.Forget(ctx, userId, drafts)
	if err != nil {
		return nil, err
	}
	mapper := func(result *memory.PreferenceForgetResult) *vo.ForgetPreferenceItemResult {
		return &vo.ForgetPreferenceItemResult{
			Slot:         string(result.Slot),
			Value:        result.Value,
			Deleted:      result.Deleted,
			MatchedValue: result.MatchedValue,
			Ambiguous:    result.Ambiguous,
			Reason:       result.Reason,
		}
	}
	result := &vo.ForgetPreferenceResult{
		ToolPayload: vo.ToolPayload{Tool: forgetPreferenceToolName},
		Items:       utils.Map(results, mapper),
		Truncated:   truncated,
	}
	modelView := &ForgetPreferenceModelView{
		Items:     result.Items,
		Truncated: result.Truncated,
	}
	return NewToolOutputWithModel(modelView, result)
}
