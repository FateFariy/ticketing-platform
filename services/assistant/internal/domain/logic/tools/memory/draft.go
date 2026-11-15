package memory

import (
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// PreferenceDraft 单条记忆偏好的写入内容，含槽位、取值、极性与用户原话
type PreferenceDraft struct {
	Slot     enum.Slot               `json:"slot"`     // 记忆槽位
	Value    string                  `json:"value"`    // 偏好取值
	Polarity enum.PreferencePolarity `json:"polarity"` // 偏好极性
	Content  string                  // 归一前的用户原话，空表示与取值相同
}

// Key 以（槽位, 取值）生成索引键，用于逐项结果索引
func (d *PreferenceDraft) Key() string {
	return string(d.Slot) + "\x00" + d.Value
}

// PreferenceDrafts 偏好草案集合，承载写入前的白名单过滤与去重
type PreferenceDrafts []*PreferenceDraft

// Sanitize 过滤越界槽位、空取值与非法极性，并按（槽位, 取值）去重保留最后一条
func (d PreferenceDrafts) Sanitize() PreferenceDrafts {
	normalized := utils.Map(d, func(draft *PreferenceDraft) *PreferenceDraft {
		return &PreferenceDraft{
			Slot:     draft.Slot,
			Value:    utils.Trim(draft.Value),
			Polarity: draft.Polarity,
		}
	})
	valid := utils.Filter(normalized, func(draft *PreferenceDraft) bool {
		return draft.Value != "" && draft.Slot.IsMemorySlot() && draft.Polarity.IsValid()
	})
	return utils.DistinctKeepLast(valid, func(draft *PreferenceDraft) string { return draft.Key() })
}

// resolveWrite 待写入的偏好内容
type resolveWrite struct {
	Slot     enum.Slot               // 记忆槽位
	Value    string                  // 归一后的取值
	Polarity enum.PreferencePolarity // 偏好极性
	Content  string                  // 归一前的用户原话
}

// resolveDelete 待删除的偏好定位
type resolveDelete struct {
	Slot  enum.Slot // 记忆槽位
	Value string    // 偏好取值
}

// resolvePlan 一次写入的冲突消解计划：先写后删，删除 0 行按成功处理
type resolvePlan struct {
	upserts []resolveWrite
	deletes []resolveDelete
}

// mergePolarity 按（槽位族, 规范值）归并，同一规范值出现相反极性时只保留入参顺序中最后一条
func (d PreferenceDrafts) mergePolarity() PreferenceDrafts {
	normalized := utils.Map(d, func(draft *PreferenceDraft) *PreferenceDraft {
		return &PreferenceDraft{
			Slot:     draft.Slot,
			Value:    utils.Trim(draft.Value),
			Polarity: draft.Polarity,
			Content:  draft.Content,
		}
	})
	valid := utils.Filter(normalized, func(draft *PreferenceDraft) bool {
		if draft.Value == "" || !draft.Polarity.IsValid() {
			return false
		}
		schema, ok := draft.Slot.Schema()
		if !ok {
			return false
		}
		_, _, ok = schema.Slots()
		return ok
	})
	return utils.DistinctKeepLast(valid, func(draft *PreferenceDraft) string {
		schema, _ := draft.Slot.Schema()
		return string(schema) + "\x00" + draft.Value
	})
}

// resolvePlan 按槽位与取值生成消解计划：
// 先按（槽位族, 规范值）归并，同一规范值出现相反极性时只保留入参中最后一条，不生成互删；
// 同值同极性只写一次；写入任一极性时清理对立槽位的同值条目（即极性反转覆盖，删除 0 行按成功）；
// 同槽位新值只新增，不删除同槽既有值
func (d PreferenceDrafts) resolvePlan() *resolvePlan {
	plan := &resolvePlan{}
	for _, draft := range d.mergePolarity() {
		schema, ok := draft.Slot.Schema()
		if !ok {
			continue
		}
		prefer, avoid, ok := schema.Slots()
		if !ok {
			continue
		}
		plan.upserts = append(plan.upserts, resolveWrite{
			Slot:     draft.Slot,
			Value:    draft.Value,
			Polarity: draft.Polarity,
			Content:  draft.Content,
		})
		switch draft.Slot {
		case prefer:
			plan.deletes = append(plan.deletes, resolveDelete{Slot: avoid, Value: draft.Value})
		case avoid:
			plan.deletes = append(plan.deletes, resolveDelete{Slot: prefer, Value: draft.Value})
		}
	}
	return plan
}
