// Package adapter 声明 assistant 域依赖的仓储端口，实现落在 infrastructure/persistence
package adapter

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// ConversationRepository 会话仓储：持有会话执行权与租约的读写
type ConversationRepository interface {
	// SelectConversationById 按会话 ID 与用户 ID 查询会话；归属不符或不存在时直接返回 ErrRunNotFound
	SelectConversationById(ctx context.Context, conversationId string, userId int64) (*entity.Conversation, error)

	// UpsertConversation 插入会话，已存在时不覆盖执行权字段
	UpsertConversation(ctx context.Context, s *entity.Conversation) error

	// UpdateConversationClaim 以单条条件更新抢占执行权，返回受影响行数，0 行表示抢占失败
	UpdateConversationClaim(ctx context.Context, s *entity.Conversation) (int64, error)

	// UpdateConversationLease 续租：仅当会话仍由 owner 持有时延长租约，返回受影响行数
	UpdateConversationLease(ctx context.Context, conversationId, owner string, leaseExpireAt time.Time) (int64, error)

	// DeleteConversationClaim 释放执行权：仅当会话仍由 owner 持有时清空执行权字段，返回受影响行数
	DeleteConversationClaim(ctx context.Context, conversationId, owner string) (int64, error)

	// ListConversationsByUser 按用户列举会话，返回标题与更新时间，按更新时间倒序
	ListConversationsByUser(ctx context.Context, userId int64, limit int) ([]*entity.Conversation, error)

	// UpdateConversationTitle 仅在标题为空时写入首条提问生成的标题，返回受影响行数
	UpdateConversationTitle(ctx context.Context, conversationId, title string) (int64, error)
}

// ConversationTurnRepository 对话轮次仓储
type ConversationTurnRepository interface {
	// InsertTurn 写入一轮问答，answer 留空等待成功收口补写
	InsertTurn(ctx context.Context, turn *entity.ConversationTurn) error

	// UpdateTurnAnswer 按轮次 ID 与会话 ID 补写助手回答
	UpdateTurnAnswer(ctx context.Context, conversationId, turnId, answer string) error

	// ListTurnByConversation 按会话归属列出最近轮次，按 created_at 倒序返回；limit <= 0 时返回空切片
	ListTurnByConversation(ctx context.Context, userId int64, conversationId string, limit int) ([]*entity.ConversationTurn, error)
}

// AgentRunRepository 轮次运行态仓储
type AgentRunRepository interface {
	// UpsertAgentRun 写入运行记录，冲突时刷新状态与终态字段
	UpsertAgentRun(ctx context.Context, run *entity.AgentRun) error

	// SelectAgentRunById 按用户与运行 ID 查询运行记录，未命中返回 6003
	SelectAgentRunById(ctx context.Context, userId int64, runId string) (*entity.AgentRun, error)

	// UpdateAgentRunTerminal 以运行实体更新终态：仅当该轮仍为 running 时按实体状态、最终文本、步数与结束时间条件更新，返回受影响行数
	UpdateAgentRunTerminal(ctx context.Context, run *entity.AgentRun) (int64, error)

	// UpdateAgentRunPartial 补写取消轮次的半截文本与步数：仅当状态为 cancelled 且 final_text 为空时生效
	UpdateAgentRunPartial(ctx context.Context, run *entity.AgentRun) (int64, error)
}

// UserPreferenceRepository 长期记忆偏好仓储
type UserPreferenceRepository interface {
	// ListUserPreferenceByUser 按更新时间倒序列出用户偏好；limit <= 0 时返回空切片
	ListUserPreferenceByUser(ctx context.Context, userId int64, limit int) ([]*entity.UserPreference, error)

	// UpsertUserPreferences 一次写入整批偏好，空切片直接返回，唯一键冲突时刷新用户原话与更新时间
	UpsertUserPreferences(ctx context.Context, preferences []*entity.UserPreference) error

	// DeleteUserPreferenceByIds 按偏好 ID 与用户归属物理删除；未传 preferenceIds 时清空该用户全部偏好，0 行视为成功
	DeleteUserPreferenceByIds(ctx context.Context, userId int64, preferenceIds ...string) (int64, error)

	// DeleteUserPreferenceBySlot 按槽位与取值物理删除；value 为空表示清空整个槽位，返回受影响行数
	DeleteUserPreferenceBySlot(ctx context.Context, userId int64, slot enum.Slot, value string) (int64, error)
}
