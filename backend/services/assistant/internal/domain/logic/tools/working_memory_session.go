package tools

import (
	"context"
	"slices"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// workingMemorySessionFrom 从运行上下文取当前轮的工作记忆收集会话，未注入时返回 nil
func workingMemorySessionFrom(ctx context.Context) *adapter.WorkingMemorySession {
	session, ok := adapter.WorkingMemorySessionFrom(ctx)
	if !ok {
		return nil
	}
	return session
}

// recordWorkingMemory 在构建最终展示节目卡后记录展示 ID 与持久化条件候选；
// 相似推荐只累计 ID，不改条件；返回会话累积列表供事件侧回传
func recordWorkingMemory(session *adapter.WorkingMemorySession, cards []*vo.ModelProgramCard,
	workingMemory *vo.WorkingMemory, similar bool) {
	if session == nil {
		return
	}
	var conditions *vo.WorkingMemorySpec
	if !similar && workingMemory != nil {
		conditions = workingMemoryConditions(&workingMemory.Spec)
	}
	displayed := utils.Map(cards, func(card *vo.ModelProgramCard) int64 { return card.ProgramId })
	accumulated := session.Record(displayed, conditions)
	if workingMemory != nil {
		workingMemory.SearchedProgramIds = accumulated
	}
}

// workingMemoryConditions 持久化侧投影：从事件侧生效条件剔除记忆来源标签与排除标签
func workingMemoryConditions(spec *vo.WorkingMemorySpec) *vo.WorkingMemorySpec {
	conditions := *spec
	conditions.Tags = utils.Filter(spec.Tags, func(tag *vo.TagCondition) bool {
		return tag.Source != enum.TagSourceMemory && tag.Polarity != enum.TagPolarityExclude
	})
	conditions.UnrestrictedKinds = slices.Clone(spec.UnrestrictedKinds)
	return &conditions
}
