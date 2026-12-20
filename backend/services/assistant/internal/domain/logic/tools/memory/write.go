package memory

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

const preferenceForgetScan = 50 // 遗忘前读回存量偏好的扫描上限

// 记忆写入的逐项失败原因
const (
	PreferenceWriteReasonInvalidSlot = "invalid_slot" // 槽位为空或不属于六个记忆槽位
	PreferenceWriteReasonNotMatched  = "not_matched"  // 取值在节目库中未命中
	PreferenceWriteReasonWriteFailed = "write_failed" // 落库失败
)

// 记忆遗忘的逐项失败原因
const (
	PreferenceForgetReasonInvalidSlot  = "invalid_slot"  // 槽位为空或不属于六个记忆槽位
	PreferenceForgetReasonDeleteFailed = "delete_failed" // 读回存量或删除失败
)

// PreferenceDraft 单条记忆偏好入参，含槽位与取值
type PreferenceDraft struct {
	Slot  enum.Slot `json:"slot"`
	Value string    `json:"value"` // 遗忘时留空表示清空该槽位
}

// key 以（槽位, 取值）生成索引键，用于逐项结果索引
func (d *PreferenceDraft) key() string {
	return string(d.Slot) + "\x00" + d.Value
}

// PreferenceWriter 记忆写入与遗忘能力契约，均为批量入参与逐项结果
type PreferenceWriter interface {
	// Write 批量写入偏好：白名单 → 去重 → 逐项归一 → 整批消解 → 一次落库；
	// 非法槽位、未命中与归一不可用只标记该项并返回等长逐项结果；
	// 身份缺失与落库失败属于整调用失败，只返回 error、结果为空
	Write(ctx context.Context, userId int64, drafts []*PreferenceDraft) ([]*PreferenceWriteResult, error)

	// Forget 批量遗忘偏好：一次读回存量后逐项匹配删除，取值为空清空该槽位；
	// 单项删除失败只标记该项；身份缺失与读回存量失败等整调用失败只返回 error、结果为空
	Forget(ctx context.Context, userId int64, drafts []*PreferenceDraft) ([]*PreferenceForgetResult, error)
}

// PreferenceWriteResult 单条写入结果
type PreferenceWriteResult struct {
	Slot    enum.Slot
	Value   string
	Written bool
	Reason  string // 失败原因，空表示成功
}

func (p *PreferenceWriteResult) key() string {
	return string(p.Slot) + "\x00" + p.Value
}

// PreferenceForgetResult 单条遗忘结果
type PreferenceForgetResult struct {
	Slot         enum.Slot
	Value        string
	Deleted      int64
	MatchedValue string // 唯一包含命中时实际删除的库中取值
	Ambiguous    bool   // 槽族内多命中，本次未删除
	Reason       string // 失败原因，空表示已执行
}

// matchFort 在存量中定位待删条目：同槽精确命中优先，否则槽族内包含匹配；多命中记日志并返回 ambiguous
func (u UserPreferences) matchFort(slot enum.Slot, value string) (*entity.UserPreference, bool) {
	if at := slices.IndexFunc(u, func(preference *entity.UserPreference) bool {
		return preference.Slot == slot && preference.Value == value
	}); at >= 0 {
		return u[at], false
	}
	schema := slot.Schema()
	matched := utils.Filter(u, func(preference *entity.UserPreference) bool {
		return preference.Slot.Schema() == schema && strings.Contains(preference.Value, value)
	})
	switch len(matched) {
	case 0:
		return nil, false
	case 1:
		return matched[0], false
	default:
		logx.Errorf("记忆遗忘多命中不删除: slot=%s value=%s matches=%d", slot, value, len(matched))
		return nil, true
	}
}

// Write 批量写入偏好：规范值落 Value、归一前原话落 Content；逐项失败标记原因，身份缺失、归一端口与落库失败返回 error。
func (m *Manager) Write(ctx context.Context, userId int64, drafts []*PreferenceDraft) ([]*PreferenceWriteResult, error) {
	results := utils.Map(drafts, func(draft *PreferenceDraft) *PreferenceWriteResult {
		return &PreferenceWriteResult{Slot: draft.Slot, Value: draft.Value}
	})
	if len(drafts) == 0 {
		return results, nil
	}
	if userId == 0 {
		return nil, fmt.Errorf("记忆写入缺少用户身份")
	}
	sanitized := utils.DistinctFunc(drafts, func(draft *PreferenceDraft) string { return draft.key() })
	sanitized = utils.Filter(sanitized, func(draft *PreferenceDraft) bool {
		return draft.Slot.IsMemorySlot() && draft.Value != ""
	})
	values, err := m.normalizer.normalizeValues(ctx, sanitized)
	if err != nil {
		return nil, err
	}
	normalized := utils.MapBy(values, func(result normalizeResult) (string, normalizeResult) {
		return result.draft.key(), result
	})
	writes := make([]*mergeWrite, 0, len(sanitized))
	for _, draft := range sanitized {
		value, ok := normalizeWriteValue(normalized[draft.key()])
		if !ok {
			continue
		}
		writes = append(writes, &mergeWrite{
			Slot:     draft.Slot,
			Value:    value,
			Polarity: draft.Slot.Polarity(),
			Content:  draft.Value,
		})
	}
	if err = m.resolve(ctx, userId, writes); err != nil {
		return nil, err
	}
	for i, draft := range drafts {
		result := results[i]
		if !draft.Slot.IsMemorySlot() {
			result.Reason = PreferenceWriteReasonInvalidSlot
			continue
		}
		outcome := normalized[result.key()]
		value, ok := normalizeWriteValue(outcome)
		switch {
		case result.Value == "":
			result.Reason = PreferenceWriteReasonNotMatched
		case outcome.failed:
			result.Reason = PreferenceWriteReasonWriteFailed
		case !ok:
			result.Reason = PreferenceWriteReasonNotMatched
		default:
			result.Value = value
			result.Written = true
		}
	}
	return results, nil
}

// Forget 批量遗忘偏好：一次读回存量后按槽位族归一并逐项匹配删除，空值清空整槽。
// 零候选时用请求原值，精确命中优先、槽族内包含匹配次之，多命中不删并标记。
// 单项失败标记该项；身份缺失、归一端口失败与读回存量失败属于整调用失败，只返回 error。
func (m *Manager) Forget(ctx context.Context, userId int64, drafts []*PreferenceDraft) ([]*PreferenceForgetResult, error) {
	results := utils.Map(drafts, func(draft *PreferenceDraft) *PreferenceForgetResult {
		return &PreferenceForgetResult{
			Slot:  draft.Slot,
			Value: draft.Value,
		}
	})
	if len(drafts) == 0 {
		return results, nil
	}
	if userId == 0 {
		return nil, fmt.Errorf("记忆遗忘缺少用户身份")
	}
	needStock := false
	for i, draft := range drafts {
		if !draft.Slot.IsMemorySlot() {
			results[i].Reason = PreferenceForgetReasonInvalidSlot
			continue
		}
		if results[i].Value != "" {
			needStock = true
		}
	}
	stock := UserPreferences{}
	if needStock {
		preferences, err := m.repo.ListUserPreferenceByUser(ctx, userId, preferenceForgetScan)
		if err != nil {
			return nil, fmt.Errorf("读取用户 %d 偏好失败: %w", userId, err)
		}
		stock = preferences
	}
	normalized, err := m.normalizer.normalizeValues(ctx, drafts)
	if err != nil {
		return nil, err
	}
	lookups := make([]string, len(drafts))
	for i, result := range normalized {
		lookups[i] = result.draft.Value
		if result.failed || len(result.candidates) == 0 {
			continue
		}
		lookups[i] = result.candidates[0]
	}
	for i, result := range results {
		if result.Reason != "" {
			continue
		}
		if result.Value == "" {
			deleted, err := m.repo.DeleteUserPreferenceBySlot(ctx, userId, result.Slot, "")
			if err != nil {
				result.Reason = PreferenceForgetReasonDeleteFailed
				logx.Errorf("清空记忆槽位失败 slot=%s: %v", result.Slot, err)
				continue
			}
			result.Deleted = deleted
			continue
		}
		target, ambiguous := stock.matchFort(result.Slot, lookups[i])
		if ambiguous {
			result.Ambiguous = true
			continue
		}
		if target == nil {
			continue
		}
		deleted, err := m.repo.DeleteUserPreferenceBySlot(ctx, userId, target.Slot, target.Value)
		if err != nil {
			result.Reason = PreferenceForgetReasonDeleteFailed
			logx.Errorf("删除记忆偏好失败 slot=%s value=%s: %v", target.Slot, target.Value, err)
			continue
		}
		matched := target.Value
		if target.Content != "" {
			matched = target.Content
		}
		if matched != result.Value {
			result.MatchedValue = matched
		}
		result.Deleted = deleted
	}
	return results, nil
}

// resolve 执行消解计划：整批一次落库，成功后再删除对立槽位的同值条目，删除失败只记日志
func (m *Manager) resolve(ctx context.Context, userId int64, writes []*mergeWrite) error {
	plan := mergeWrites(writes)
	preferences := utils.Map(plan.upserts, func(write *mergeWrite) *entity.UserPreference {
		return &entity.UserPreference{
			PreferenceId: m.newId(),
			UserId:       userId,
			Schema:       write.Slot.Schema(),
			Slot:         write.Slot,
			Value:        write.Value,
			Polarity:     write.Polarity,
			Content:      write.Content,
		}
	})
	if err := m.repo.UpsertUserPreferences(ctx, preferences); err != nil {
		return err
	}
	for _, target := range plan.deletes {
		if _, err := m.repo.DeleteUserPreferenceBySlot(ctx, userId, target.Slot, target.Value); err != nil {
			logx.Errorf("记忆反极性删除失败 slot=%s value=%s: %v", target.Slot, target.Value, err)
		}
	}
	return nil
}

// normalizeWriteValue 把统一归一结果解释为写入决策：失败或正向零候选不写；负向零候选保留原值；有候选取规范值
func normalizeWriteValue(result normalizeResult) (string, bool) {
	switch {
	case result.failed:
		return "", false
	case len(result.candidates) == 0:
		if result.draft.Slot.Polarity().IsAvoid() {
			return result.draft.Value, true
		}
		return "", false
	default:
		return result.candidates[0], true
	}
}
