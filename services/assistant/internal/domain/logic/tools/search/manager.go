// Package search 实现演出检索推荐流水线：规格合成、语义归一、行为信号、硬约束过滤、三级放宽与七信号排序
package search

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	defaultSearchLimit    int32 = 20 // 默认初始检索条数
	defaultSearchMaxLimit int32 = 50 // 默认翻倍重查上限
)

// ProgramSearcher 检索能力契约：领域内部能力，由工具外壳依赖、本包 Manager 实现
type ProgramSearcher interface {
	// Search 按会话与用户身份执行本轮检索，返回领域结果
	Search(ctx context.Context, in *vo.SearchInput) (*vo.SearchOutput, error)
}

// ManagerDeps 检索推荐管理器依赖；Memory 为 nil 表示关闭记忆偏好补空
type ManagerDeps struct {
	Query          adapter.ProgramQueryClient // 节目检索端口
	Probe          adapter.ProgramQueryClient // 语义归一试查端口，nil 时复用 Query
	Signals        *SignalLoader              // 行为信号加载
	Baselines      adapter.AppliedSpecStore   // 生效规格会话缓存
	Memory         memory.PreferenceReader    // 记忆偏好读取端口
	Weights        *RankWeights               // 七信号排序权重
	DateWidenDays  int                        // 放宽时时间窗前后扩展天数
	MetroCities    []string                   // 可放宽的城市圈
	SearchLimit    int32                      // 初始检索条数
	SearchMaxLimit int32                      // 翻倍重查上限
	Now            func() time.Time           // 注入时钟
}

// Manager 检索推荐管理器：实现本包 ProgramSearcher 契约，内部收口各流水线组件
type Manager struct {
	*ManagerDeps
	normalizer *Normalizer
	filter     *ConstraintFilter
	ranker     *Ranker
	relaxer    *Relaxer
}

var _ ProgramSearcher = (*Manager)(nil)

// NewManager 构造检索推荐管理器；关键依赖缺失属于装配期错误
func NewManager(deps *ManagerDeps) *Manager {
	if deps == nil || deps.Query == nil || deps.Signals == nil || deps.Baselines == nil ||
		deps.Weights == nil || deps.Now == nil {
		panic("assistant: 检索推荐管理器依赖不完整")
	}
	limit := deps.SearchLimit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	maxLimit := deps.SearchMaxLimit
	if maxLimit <= 0 {
		maxLimit = defaultSearchMaxLimit
	}
	if maxLimit < limit {
		maxLimit = limit
	}
	deps.SearchLimit = limit
	deps.SearchMaxLimit = maxLimit
	probe := deps.Probe
	if probe == nil {
		probe = deps.Query
	}
	return &Manager{
		ManagerDeps: deps,
		normalizer:  NewNormalizer(probe),
		filter:      NewConstraintFilter(),
		ranker:      NewRanker(deps.Weights, deps.Now),
		relaxer:     NewRelaxer(deps.DateWidenDays, deps.MetroCities),
	}
}
