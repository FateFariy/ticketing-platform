package memory

import (
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// PreferenceDraft 单条记忆偏好的写入内容，含槽位、取值与极性
type PreferenceDraft struct {
	Slot     enum.Slot               `json:"slot"`     // 记忆槽位
	Value    string                  `json:"value"`    // 偏好取值
	Polarity enum.PreferencePolarity `json:"polarity"` // 偏好极性
}

// draftKey 以（槽位, 取值）生成索引键
func draftKey(slot enum.Slot, value string) string {
	return string(slot) + "\x00" + value
}

// Key 以（槽位, 取值）生成索引键，用于逐项结果索引
func (d *PreferenceDraft) Key() string {
	return draftKey(d.Slot, d.Value)
}

// PreferenceDrafts 偏好草案集合，承载写入前的白名单过滤与去重
type PreferenceDrafts []*PreferenceDraft

// Sanitize 去首尾空白，过滤越界槽位、空取值与非法极性，并按（槽位, 取值）去重保留最后一条
func (d PreferenceDrafts) Sanitize() PreferenceDrafts {
	trimmed := utils.Map(d, func(draft *PreferenceDraft) *PreferenceDraft {
		return &PreferenceDraft{
			Slot:     draft.Slot,
			Value:    utils.Trim(draft.Value),
			Polarity: draft.Polarity,
		}
	})
	valid := utils.Filter(trimmed, func(draft *PreferenceDraft) bool {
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
	upserts []*resolveWrite
	deletes []*resolveDelete
}

// writeSchemaKey 以（槽位族, 规范值）生成归并键
func writeSchemaKey(slot enum.Slot, value string) string {
	schema, _ := slot.Schema()
	return string(schema) + "\x00" + value
}

// planWrites 按（槽位族, 规范值）归并写入项并生成消解计划：
// 同一规范值出现相反极性时只保留入参中最后一条，不生成互删；
// 写入任一极性时清理对立槽位的同值条目（即极性反转覆盖，删除 0 行按成功）；
// 同槽位新值只新增，不删除同槽既有值
func planWrites(writes []*resolveWrite) *resolvePlan {
	plan := &resolvePlan{}
	merged := utils.DistinctKeepLast(writes, func(write *resolveWrite) string {
		return writeSchemaKey(write.Slot, write.Value)
	})
	for _, write := range merged {
		schema, ok := write.Slot.Schema()
		if !ok {
			continue
		}
		prefer, avoid, ok := schema.Slots()
		if !ok {
			continue
		}
		plan.upserts = append(plan.upserts, write)
		switch write.Slot {
		case prefer:
			plan.deletes = append(plan.deletes, &resolveDelete{Slot: avoid, Value: write.Value})
		case avoid:
			plan.deletes = append(plan.deletes, &resolveDelete{Slot: prefer, Value: write.Value})
		}
	}
	return plan
}
