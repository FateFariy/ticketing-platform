package logic

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/run"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
)

// assistantLogic AssistantLogic 的默认实现
type assistantLogic struct {
	turnsRepo       adapter.ConversationTurnRepository // 对话轮次仓储
	runsRepo        adapter.AgentRunRepository         // 轮次运行态仓储
	preferences     adapter.UserPreferenceRepository   // 偏好查询仓储，管理接口不依赖记忆开关
	retentionWindow time.Duration                      // 历史轮次留存窗口
	now             func() time.Time                   // 时钟注入
	executor        *run.Executor
}

var _ AssistantLogic = (*assistantLogic)(nil)

// NewAssistantLogic 构造领域逻辑入口；关键依赖缺失属于装配期错误
func NewAssistantLogic(conversationsRepo adapter.ConversationRepository, turnsRepo adapter.ConversationTurnRepository,
	runsRepo adapter.AgentRunRepository, runner adapter.AgentRunner,
	memory memory.PreferenceReader, preferences adapter.UserPreferenceRepository,
	leaseTTL time.Duration, touchInterval time.Duration, historyTurns int, retentionWindow time.Duration,
	injectWindow time.Duration, workingMemoryStore adapter.WorkingMemoryStore, owner string,
	now func() time.Time, newId func() string) AssistantLogic {
	return &assistantLogic{
		turnsRepo:       turnsRepo,
		runsRepo:        runsRepo,
		preferences:     preferences,
		retentionWindow: retentionWindow,
		now:             now,
		executor: run.NewRunExecutor(conversationsRepo, turnsRepo, runsRepo, runner, memory,
			workingMemoryStore, leaseTTL, touchInterval, historyTurns, retentionWindow, injectWindow,
			owner, now, newId),
	}
}

// Run 执行一轮对话：委派无状态执行器完成抢占、生成与收口
func (l *assistantLogic) Run(ctx context.Context, emit adapter.Emitter, userId int64, message string) error {
	return l.executor.Execute(ctx, emit, userId, message)
}

// GetRun 按身份查询轮次，未命中由仓储返回 6003
func (l *assistantLogic) GetRun(ctx context.Context, userId int64, runId string) (*entity.AgentRun, error) {
	return l.runsRepo.SelectAgentRunById(ctx, userId, runId)
}

// ListMessages 按用户读取留存窗口内最近 limit 轮问答对后反转为升序，空结果返回空切片
func (l *assistantLogic) ListMessages(ctx context.Context, userId int64, limit int) ([]*entity.ConversationTurn, error) {
	cutoff := l.now().Add(-l.retentionWindow)
	list, err := l.turnsRepo.ListTurnByUser(ctx, userId, limit, cutoff)
	if err != nil {
		return nil, err
	}
	ascending := make([]*entity.ConversationTurn, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		ascending = append(ascending, list[i])
	}
	return ascending, nil
}

// ListPreferences 按更新时间倒序读取用户偏好；偏好仓储未装配时返回空切片
func (l *assistantLogic) ListPreferences(ctx context.Context, userId int64, limit int) ([]*entity.UserPreference, error) {
	if l.preferences == nil {
		return []*entity.UserPreference{}, nil
	}
	return l.preferences.ListUserPreferenceByUser(ctx, userId, limit)
}

// DeleteUserPreferences 按偏好 ID 与用户归属物理删除指定偏好，不传 ID 即清空全部；偏好仓储未装配时按 0 行幂等成功处理
func (l *assistantLogic) DeleteUserPreferences(ctx context.Context, userId int64, preferenceIds ...string) (int64, error) {
	if l.preferences == nil {
		return 0, nil
	}
	return l.preferences.DeleteUserPreferenceByIds(ctx, userId, preferenceIds...)
}
