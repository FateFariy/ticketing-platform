package memory

import (
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// mergeWrite 待写入的偏好内容
type mergeWrite struct {
	Slot     enum.Slot
	Value    string // 归一后的取值
	Polarity enum.PreferencePolarity
	Content  string // 归一前的用户原话
}

// schemaKey 以（槽位族, 规范值）生成归并键
func (w mergeWrite) schemaKey() string {
	return string(w.Slot.Schema()) + "\x00" + w.Value
}

// mergeDelete 待删除的偏好定位
type mergeDelete struct {
	Slot  enum.Slot
	Value string
}

// mergePlan 一次写入的冲突消解计划：先写后删
type mergePlan struct {
	upserts []*mergeWrite
	deletes []*mergeDelete
}

// mergeWrites 按（槽位族, 规范值）归并写入项生成消解计划：同值相反极性只保留最后一条，
// 写入任一极性时清理对立槽位同值；同槽位新值只新增。入参须为已校验的记忆槽位
func mergeWrites(writes []*mergeWrite) *mergePlan {
	plan := &mergePlan{}
	merged := utils.DistinctKeepLast(writes, func(write *mergeWrite) string {
		return write.schemaKey()
	})
	for _, write := range merged {
		prefer, avoid := write.Slot.Schema().Slots()
		plan.upserts = append(plan.upserts, write)
		switch write.Slot {
		case prefer:
			plan.deletes = append(plan.deletes, &mergeDelete{Slot: avoid, Value: write.Value})
		case avoid:
			plan.deletes = append(plan.deletes, &mergeDelete{Slot: prefer, Value: write.Value})
		}
	}
	return plan
}
