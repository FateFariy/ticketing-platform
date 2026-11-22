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

// PreferenceWriter 记忆写入与遗忘能力契约，均为批量入参与逐项结果
type PreferenceWriter interface {
	// Write 批量写入偏好：白名单 → 去重 → 逐项归一 → 整批消解 → 逐项落库；
	// 返回与入参等长的逐项结果，单条失败只标记该项，工具整体不报错
	Write(ctx context.Context, userId int64, drafts []*PreferenceDraft) []*PreferenceWriteResult

	// Forget 批量遗忘偏好：一次读回存量后逐项匹配删除，取值为空清空该槽位
	Forget(ctx context.Context, userId int64, items []*PreferenceForgetInput) []*PreferenceForgetResult
}

// PreferenceForgetInput 单条遗忘请求
type PreferenceForgetInput struct {
	Slot  enum.Slot // 记忆槽位
	Value string    // 偏好取值，留空表示清空该槽位
}

// PreferenceWriteResult 单条写入结果
type PreferenceWriteResult struct {
	Slot    enum.Slot // 记忆槽位
	Value   string    // 去除首尾空白后的取值
	Written bool      // 是否写入成功
	Reason  string    // 失败原因，空表示成功
}

// writeItem 单条写入在各阶段累加的状态
type writeItem struct {
	result  *PreferenceWriteResult // 对应逐项结果
	outcome tagNormalizeOutcome    // 归一结果
	failed  bool                   // 落库是否失败
}

// PreferenceForgetResult 单条遗忘结果
type PreferenceForgetResult struct {
	Slot         enum.Slot // 记忆槽位
	Value        string    // 请求取值
	Deleted      int64     // 删除条数
	MatchedValue string    // 唯一包含命中时实际删除的库中取值
	Ambiguous    bool      // 槽族内多命中，本次未删除
	Reason       string    // 失败原因，空表示已执行
}

// matchFort 在存量偏好中定位待删除条目：同槽位精确命中优先；
// 无精确命中时在槽族内匹配库中值包含请求值的条目，唯一命中返回该条；
// 多命中返回 ambiguous=true 并记录日志，由调用方按未删除处理
func (u UserPreferences) matchFort(slot enum.Slot, value string) (*entity.UserPreference, bool) {
	if at := slices.IndexFunc(u, func(preference *entity.UserPreference) bool {
		return preference.Slot == slot && preference.Value == value
	}); at >= 0 {
		return u[at], false
	}
	schema, ok := slot.Schema()
	if !ok {
		return nil, false
	}
	matched := utils.Filter(u, func(preference *entity.UserPreference) bool {
		factSchema, ok := preference.Slot.Schema()
		return ok && factSchema == schema && strings.Contains(preference.Value, value)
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

// Write 批量写入偏好：白名单 → 去重 → 按维度批量归一 → 整批消解 → 逐项落库。
// 规范值落 Value、归一前原话落 Content；返回与入参等长的逐项结果，
// 非法槽位、未命中、归一不可用与落库失败只标记该项，不影响同批其余条目。
func (m *Manager) Write(ctx context.Context, userId int64, drafts []*PreferenceDraft) []*PreferenceWriteResult {
	results := utils.Map(drafts, func(draft *PreferenceDraft) *PreferenceWriteResult {
		return &PreferenceWriteResult{Slot: draft.Slot, Value: utils.Trim(draft.Value)}
	})
	if len(drafts) == 0 {
		return results
	}
	if userId == 0 {
		logx.Errorf("记忆写入缺少用户身份，跳过 %d 条", len(drafts))
		for _, result := range results {
			result.Reason = PreferenceWriteReasonWriteFailed
		}
		return results
	}
	items := make([]*writeItem, len(drafts))
	for i, draft := range drafts {
		items[i] = &writeItem{result: results[i]}
		if !draft.Slot.IsMemorySlot() {
			results[i].Reason = PreferenceWriteReasonInvalidSlot
		}
	}
	sanitized := PreferenceDrafts(drafts).Sanitize()
	normalized := m.normalizeDrafts(ctx, sanitized)
	writes := utils.Map(
		utils.Filter(sanitized, func(draft *PreferenceDraft) bool {
			return normalized[draft.Key()].write
		}),
		func(draft *PreferenceDraft) *resolveWrite {
			return &resolveWrite{
				Slot:     draft.Slot,
				Value:    normalized[draft.Key()].value,
				Polarity: draft.Polarity,
				Content:  draft.Value,
			}
		},
	)
	failures := m.resolve(ctx, userId, writes)
	for _, item := range items {
		if item.result.Reason != "" {
			continue
		}
		item.outcome = normalized[draftKey(item.result.Slot, item.result.Value)]
		if item.outcome.write {
			item.failed = failures[draftKey(item.result.Slot, item.outcome.value)] != nil
		}
	}
	for _, item := range items {
		if item.result.Reason != "" {
			continue
		}
		result := item.result
		switch {
		case result.Value == "":
			result.Reason = PreferenceWriteReasonNotMatched
		case item.outcome.failed:
			result.Reason = PreferenceWriteReasonWriteFailed
		case !item.outcome.write:
			result.Reason = PreferenceWriteReasonNotMatched
		case item.failed:
			result.Reason = PreferenceWriteReasonWriteFailed
		default:
			result.Value = item.outcome.value
			result.Written = true
		}
	}
	return results
}

// Forget 批量遗忘偏好：一次读回存量后按槽位族批量归一，再逐项匹配删除。
// 取值为空清空该槽位；取值非空时先归一为规范值（归一不可用或零候选时用请求原值），
// 精确命中优先，无精确命中时在槽族内按「库中值包含请求值」匹配；
// 唯一命中按库中规范值删除并回填库中原话，多命中不删除并标记；删除 0 行按成功处理。
func (m *Manager) Forget(ctx context.Context, userId int64, items []*PreferenceForgetInput) []*PreferenceForgetResult {
	results := utils.Map(items, func(item *PreferenceForgetInput) *PreferenceForgetResult {
		return &PreferenceForgetResult{
			Slot:  item.Slot,
			Value: utils.Trim(item.Value),
		}
	})
	if len(items) == 0 {
		return results
	}
	if userId == 0 {
		logx.Errorf("记忆遗忘缺少用户身份，跳过 %d 条", len(items))
		for _, result := range results {
			result.Reason = PreferenceForgetReasonDeleteFailed
		}
		return results
	}
	needStock := false
	for i, item := range items {
		if !item.Slot.IsMemorySlot() {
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
			logx.Errorf("读取用户 %d 偏好失败: %v", userId, err)
			for _, result := range results {
				result.Reason = utils.BlankToDefault(result.Reason, PreferenceForgetReasonDeleteFailed)
			}
			return results
		}
		stock = preferences
	}
	lookups := m.normalizeForget(ctx, items, results)
	for i, result := range results {
		if result.Reason != "" {
			continue
		}
		if result.Value == "" {
			deleted, err := m.repo.DeleteUserPreference(ctx, userId, result.Slot, "")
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
		deleted, err := m.repo.DeleteUserPreference(ctx, userId, target.Slot, target.Value)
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
	return results
}

// tagNormalizeOutcome 单条取值的归一结果
type tagNormalizeOutcome struct {
	value  string // 实际写入值
	write  bool   // 是否写入
	failed bool   // 归一不可用，按写入失败处理
}

// normalizeEntry 单条待归一取值
type normalizeEntry struct {
	index int          // 在 entries 切片中的位置
	kind  enum.TagKind // 标签维度
	value string       // 待归一取值
}

// normalizeOutcome 单条取值的归一候选，failed 表示该维度调用失败
type normalizeOutcome struct {
	candidates []string // 规范候选，空表示无候选
	failed     bool     // 该维度归一调用失败
}

// normalizeByKind 按标签维度批量归一，返回与入参等长的候选；
// 同维度只调用一次归一端口，调用失败或候选数不符时该维度标记 failed；
// 缺少归一端口时以请求原值作为唯一候选。
func (m *Manager) normalizeByKind(ctx context.Context, entries []*normalizeEntry) []*normalizeOutcome {
	outcomes := make([]*normalizeOutcome, len(entries))
	if m.normalizer == nil {
		for i, entry := range entries {
			outcomes[i] = &normalizeOutcome{candidates: []string{entry.value}}
		}
		return outcomes
	}
	groups := utils.GroupBy(entries, func(entry *normalizeEntry) (enum.TagKind, *normalizeEntry) {
		return entry.kind, entry
	})
	kinds := utils.Distinct(utils.Map(entries, func(entry *normalizeEntry) enum.TagKind { return entry.kind }))
	for _, kind := range kinds {
		group := groups[kind]
		values := utils.Map(group, func(entry *normalizeEntry) string { return entry.value })
		candidates, err := m.normalizer.NormalizeTags(ctx, kind, values)
		if err != nil || len(candidates) != len(values) {
			logx.Errorf("记忆归一失败 kind=%s values=%v: %v", kind, values, err)
			for _, entry := range group {
				outcomes[entry.index] = &normalizeOutcome{failed: true}
			}
			continue
		}
		for i, entry := range group {
			outcomes[entry.index] = &normalizeOutcome{candidates: candidates[i]}
		}
	}
	return outcomes
}

// normalizeDrafts 按标签维度批量归一：有候选取相似度最高的规范值；
// 无候选时正向槽位不写入、负向槽位保留原值；归一失败标记该项失败。
func (m *Manager) normalizeDrafts(ctx context.Context, drafts PreferenceDrafts) map[string]tagNormalizeOutcome {
	eligible := utils.Filter(drafts, func(draft *PreferenceDraft) bool {
		_, ok := draft.Slot.TagKind()
		return ok
	})
	entries := make([]*normalizeEntry, len(eligible))
	for i, draft := range eligible {
		kind, _ := draft.Slot.TagKind()
		entries[i] = &normalizeEntry{index: i, kind: kind, value: draft.Value}
	}
	candidates := m.normalizeByKind(ctx, entries)
	outcomes := make(map[string]tagNormalizeOutcome, len(drafts))
	for i, draft := range eligible {
		outcome := candidates[i]
		key := draft.Key()
		switch {
		case outcome.failed:
			outcomes[key] = tagNormalizeOutcome{failed: true}
		case len(outcome.candidates) == 0:
			if polarity, ok := draft.Slot.Polarity(); ok && polarity == enum.PreferencePolarityAvoid {
				outcomes[key] = tagNormalizeOutcome{value: draft.Value, write: true}
			}
		default:
			outcomes[key] = tagNormalizeOutcome{value: outcome.candidates[0], write: true}
		}
	}
	return outcomes
}

// resolve 执行消解计划：逐条落库，再删除对立槽位的同值条目；
// 返回按（槽位, 取值）索引的写入错误，单条失败不回滚同批其余条目，删除失败只记日志
func (m *Manager) resolve(ctx context.Context, userId int64, writes []*resolveWrite) map[string]error {
	plan := planWrites(writes)
	failures := make(map[string]error, len(plan.upserts))
	for _, write := range plan.upserts {
		schema, _ := write.Slot.Schema()
		err := m.repo.UpsertUserPreference(ctx, &entity.UserPreference{
			PreferenceId: m.newId(),
			UserId:       userId,
			Schema:       string(schema),
			Slot:         write.Slot,
			Value:        write.Value,
			Polarity:     write.Polarity,
			Content:      write.Content,
		})
		if err != nil {
			failures[draftKey(write.Slot, write.Value)] = fmt.Errorf("写入用户偏好 slot=%s value=%s: %w", write.Slot, write.Value, err)
		}
	}
	for _, target := range plan.deletes {
		if _, err := m.repo.DeleteUserPreference(ctx, userId, target.Slot, target.Value); err != nil {
			logx.Errorf("记忆反极性删除失败 slot=%s value=%s: %v", target.Slot, target.Value, err)
		}
	}
	return failures
}

// normalizeForget 按维度批量归一遗忘取值，返回与入参等长的匹配值；归一失败、零候选或缺少归一端口时退化为请求原值
func (m *Manager) normalizeForget(ctx context.Context, items []*PreferenceForgetInput, results []*PreferenceForgetResult) []string {
	lookups := utils.Map(results, func(result *PreferenceForgetResult) string { return result.Value })
	entries := make([]*normalizeEntry, 0, len(items))
	origins := make([]int, 0, len(items))
	for i, item := range items {
		if lookups[i] == "" {
			continue
		}
		kind, ok := item.Slot.TagKind()
		if !ok {
			continue
		}
		entries = append(entries, &normalizeEntry{index: len(entries), kind: kind, value: lookups[i]})
		origins = append(origins, i)
	}
	outcomes := m.normalizeByKind(ctx, entries)
	for i, outcome := range outcomes {
		if outcome.failed || len(outcome.candidates) == 0 {
			continue
		}
		lookups[origins[i]] = outcome.candidates[0]
	}
	return lookups
}
