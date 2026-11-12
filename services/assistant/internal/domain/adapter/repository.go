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
	// SelectConversationById 按会话 ID 查询会话；不存在时返回 (nil, nil)，调用方据此走创建分支
	SelectConversationById(ctx context.Context, conversationId string) (*entity.Conversation, error)

	// UpsertConversation 插入会话，已存在时不覆盖执行权字段
	UpsertConversation(ctx context.Context, s *entity.Conversation) error

	// UpdateConversationClaim 以单条条件更新抢占执行权，返回受影响行数，0 行表示抢占失败
	UpdateConversationClaim(ctx context.Context, s *entity.Conversation) (int64, error)

	// UpdateConversationLease 续租：仅当会话仍由 owner 持有时延长租约，返回受影响行数
	UpdateConversationLease(ctx context.Context, conversationId, owner string, leaseExpireAt time.Time) (int64, error)

	// DeleteConversationClaim 释放执行权：仅当会话仍由 owner 持有时清空执行权字段，返回受影响行数
	DeleteConversationClaim(ctx context.Context, conversationId, owner string) (int64, error)
}

// ConversationMessageRepository 对话消息仓储
type ConversationMessageRepository interface {
	// SelectNextMessageSeq 取会话内最大序号加一，空会话返回 1
	SelectNextMessageSeq(ctx context.Context, conversationId string) (int64, error)

	// InsertMessage 写入一条轮次消息
	InsertMessage(ctx context.Context, turn *entity.ConversationMessage) error

	// ListMessageByConversation 按会话归属列出最近轮次，按 seq 倒序返回；limit <= 0 时返回空切片
	ListMessageByConversation(ctx context.Context, userId, conversationId string, limit int) ([]*entity.ConversationMessage, error)
}

// AgentRunRepository 轮次运行态仓储
type AgentRunRepository interface {
	// UpsertAgentRun 写入运行记录，冲突时刷新状态与终态字段
	UpsertAgentRun(ctx context.Context, run *entity.AgentRun) error

	// SelectAgentRunById 按用户与运行 ID 查询运行记录，未命中返回 7003
	SelectAgentRunById(ctx context.Context, userId, runId string) (*entity.AgentRun, error)

	// UpdateAgentRunTerminal 以运行实体更新状态、最终文本、步数与结束时间，返回受影响行数
	UpdateAgentRunTerminal(ctx context.Context, run *entity.AgentRun) (int64, error)

	// UpdateAgentRunCancelled 取消置终态：仅当该轮仍为 running 时写入 cancelled 与结束时间，返回受影响行数
	UpdateAgentRunCancelled(ctx context.Context, run *entity.AgentRun) (int64, error)

	// UpdateAgentRunPartial 补写取消轮次的半截文本与步数：仅当状态为 cancelled 且 final_text 为空时生效
	UpdateAgentRunPartial(ctx context.Context, run *entity.AgentRun) (int64, error)
}

// UserPreferenceRepository 长期记忆偏好仓储
type UserPreferenceRepository interface {
	// ListUserPreferenceByUser 按更新时间倒序列出用户偏好；limit <= 0 时返回空切片
	ListUserPreferenceByUser(ctx context.Context, userId string, limit int) ([]*entity.UserPreference, error)

	// UpsertUserPreference 写入偏好，唯一键冲突时刷新极性、内容与更新时间
	UpsertUserPreference(ctx context.Context, fact *entity.UserPreference) error

	// DeleteUserPreference 物理删除偏好；value 为空表示清空整个槽位，返回受影响行数
	DeleteUserPreference(ctx context.Context, userId string, slot enum.Slot, value string) (int64, error)

	// DeleteUserPreferenceById 按偏好 ID 与用户归属物理删除单条，供偏好管理通道使用；0 行视为成功
	DeleteUserPreferenceById(ctx context.Context, userId, preferenceId string) (int64, error)
}
