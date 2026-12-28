package run

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// runWorkingMemoryManager 无状态的工作记忆管理器：仅持有固定依赖，每轮会话与会话 ID 经方法参数显式传入
type runWorkingMemoryManager struct {
	store adapter.WorkingMemoryStore
	now   func() time.Time
}

// newRunWorkingMemoryManager 构造工作记忆管理器；store 为 nil 表示能力关闭
func newRunWorkingMemoryManager(store adapter.WorkingMemoryStore, now func() time.Time) *runWorkingMemoryManager {
	return &runWorkingMemoryManager{
		store: store,
		now:   now,
	}
}

// Load 加载会话工作记忆并构造本轮候选快照；存储未装配按能力关闭返回空快照，加载失败返回 ErrUnavailable
func (m *runWorkingMemoryManager) Load(ctx context.Context, conversationId string) (*adapter.WorkingMemorySession, error) {
	if m.store == nil {
		return adapter.NewWorkingMemorySession(nil), nil
	}
	initial, err := m.store.Load(ctx, conversationId)
	if err != nil {
		logx.Errorf("加载会话 %s 工作记忆失败: %v", conversationId, err)
		return nil, common.ErrUnavailable
	}
	return adapter.NewWorkingMemorySession(initial), nil
}

// InjectContext 把本轮工作记忆收集会话写入生成上下文
func (m *runWorkingMemoryManager) InjectContext(ctx context.Context, session *adapter.WorkingMemorySession) context.Context {
	return adapter.WithWorkingMemorySession(ctx, session)
}

// Snapshot 返回 session 中 Run 开始前加载的工作记忆快照，供模型上下文注入；未命中返回 nil
func (m *runWorkingMemoryManager) Snapshot(session *adapter.WorkingMemorySession) *vo.WorkingMemory {
	if session == nil {
		return nil
	}
	return session.WorkingMemory()
}

// FormatBlock 把 Run 开始前加载的工作记忆格式化为注入模型的参考块，未命中返回空串
func (m *runWorkingMemoryManager) FormatBlock(session *adapter.WorkingMemorySession) string {
	wm := m.Snapshot(session)
	if wm == nil {
		return ""
	}
	specJson, _ := json.Marshal(wm.Spec)
	lines := []string{
		"【会话工作记忆】上一轮生效条件仅供参考，以本轮用户最新表达为准",
		"- 上次生效条件：" + string(specJson),
	}
	if len(wm.Spec.UnrestrictedKinds) > 0 {
		kindsJson, _ := json.Marshal(wm.Spec.UnrestrictedKinds)
		lines = append(lines, "- unrestrictedKinds："+string(kindsJson))
	}
	if len(wm.SearchedProgramIds) > 0 {
		idsJson, _ := json.Marshal(wm.SearchedProgramIds)
		lines = append(lines, "- searchedProgramIds："+string(idsJson))
	}
	return strings.Join(lines, "\n")
}

// Commit 成功收口后提交候选工作记忆；不可提交、无检索或候选无变化时不写，失败只记日志
func (m *runWorkingMemoryManager) Commit(ctx context.Context, conversationId string, session *adapter.WorkingMemorySession) {
	if session == nil || m.store == nil {
		return
	}
	candidate, ok := session.CommitCandidate(utils.FormatDateTime(m.now()))
	if !ok {
		return
	}
	if err := m.store.Save(ctx, conversationId, candidate); err != nil {
		logx.Errorf("提交会话 %s 工作记忆失败: %v", conversationId, err)
	}
}
