package adapter

import (
	"reflect"
	"slices"
	"sync"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// DefaultWorkingMemoryMaxIds 运行期已检索节目 ID 的默认上限，与 Conversation.WorkingMemoryMaxIds 配置默认值一致；
// 存储 Save 会按配置上限再次收敛
const DefaultWorkingMemoryMaxIds = 50

// WorkingMemorySession 运行期工作记忆候选快照：互斥保护候选条件与已检索节目 ID，
// 仅在成功收口时由持有执行权的实例提交
type WorkingMemorySession struct {
	mu                 sync.Mutex
	initial            *vo.WorkingMemory     // Run 开始前加载的快照，用于判定候选是否变化
	conditions         *vo.WorkingMemorySpec // 最近一次普通检索的持久化条件候选
	searchedProgramIds []int64               // 会话累积的已检索节目 ID，保序去重并按上限截断
	searched           bool                  // 本轮是否发生过检索
	maxIds             int                   // 已检索节目 ID 上限，构造注入
}

// NewWorkingMemorySession 构造运行期工作记忆会话：以 Run 开始前加载的快照为初始内容，maxIds 与存储上限一致
func NewWorkingMemorySession(initial *vo.WorkingMemory, maxIds int) *WorkingMemorySession {
	session := &WorkingMemorySession{
		searchedProgramIds: []int64{},
		maxIds:             maxIds,
	}
	if initial != nil {
		session.initial = cloneWorkingMemory(initial)
		session.conditions = cloneWorkingMemoryConditions(&initial.Spec)
		session.searchedProgramIds = truncateWorkingMemoryIds(initial.SearchedProgramIds, maxIds)
	}
	return session
}

// WorkingMemory 返回 Run 开始前加载的工作记忆快照，供模型上下文注入；未命中返回 nil
func (s *WorkingMemorySession) WorkingMemory() *vo.WorkingMemory {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneWorkingMemory(s.initial)
}

// Record 记录一次检索最终展示的节目 ID 与持久化条件候选；相似推荐只累计 ID 时 conditions 传 nil。
// 返回截至本次调用的会话累积列表
func (s *WorkingMemorySession) Record(programIds []int64, conditions *vo.WorkingMemorySpec) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searched = true
	s.searchedProgramIds = truncateWorkingMemoryIds(utils.AppendUnique(s.searchedProgramIds, programIds...), s.maxIds)
	if conditions != nil {
		s.conditions = cloneWorkingMemoryConditions(conditions)
	}
	return slices.Clone(s.searchedProgramIds)
}

// SearchedProgramIds 返回截至当前的会话累积已检索节目 ID 列表
func (s *WorkingMemorySession) SearchedProgramIds() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.searchedProgramIds)
}

// CommitCandidate 返回成功收口时待提交的工作记忆；本轮无检索或候选相对初始快照无变化时返回 false
func (s *WorkingMemorySession) CommitCandidate(updatedAt string) (*vo.WorkingMemory, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.searched {
		return nil, false
	}
	var (
		initialSpec vo.WorkingMemorySpec
		initialIds  []int64
	)
	if s.initial != nil {
		initialSpec = s.initial.Spec
		initialIds = s.initial.SearchedProgramIds
	}
	effective := s.conditions
	if effective == nil && s.initial != nil {
		effective = &initialSpec
	}
	if effective == nil {
		return nil, false
	}
	// 相似推荐只累计 ID，条件沿用最近一次普通检索或初始快照；两者均无变化时不写存储
	if reflect.DeepEqual(*effective, initialSpec) && slices.Equal(s.searchedProgramIds, initialIds) {
		return nil, false
	}
	return &vo.WorkingMemory{
		Spec:               *cloneWorkingMemoryConditions(effective),
		SearchedProgramIds: slices.Clone(s.searchedProgramIds),
		UpdatedAt:          updatedAt,
	}, true
}

// truncateWorkingMemoryIds 保序去重并仅保留最近 maxIds 个 ID；maxIds 非正表示不截断
func truncateWorkingMemoryIds(ids []int64, maxIds int) []int64 {
	unique := utils.Distinct(ids)
	if maxIds > 0 && len(unique) > maxIds {
		unique = unique[len(unique)-maxIds:]
	}
	return utils.CloneNonNil(unique)
}

// cloneWorkingMemoryConditions 复制持久化条件中的引用字段，避免外部改写会话快照
func cloneWorkingMemoryConditions(spec *vo.WorkingMemorySpec) *vo.WorkingMemorySpec {
	if spec == nil {
		return nil
	}
	clone := *spec
	clone.Tags = utils.ClonePointers(spec.Tags)
	clone.UnrestrictedKinds = slices.Clone(spec.UnrestrictedKinds)
	return &clone
}

// cloneWorkingMemory 复制工作记忆快照中的引用字段
func cloneWorkingMemory(memory *vo.WorkingMemory) *vo.WorkingMemory {
	if memory == nil {
		return nil
	}
	clone := *memory
	clone.Spec = *cloneWorkingMemoryConditions(&memory.Spec)
	clone.SearchedProgramIds = truncateWorkingMemoryIds(memory.SearchedProgramIds, 0)
	return &clone
}
