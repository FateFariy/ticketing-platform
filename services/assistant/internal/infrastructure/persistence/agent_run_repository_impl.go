package persistence

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence/model"
)

// AgentRunRepositoryImpl 基于 GORM 的 AgentRunRepository 实现
type AgentRunRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.AgentRunRepository = (*AgentRunRepositoryImpl)(nil)

// NewAgentRunRepository 构造运行态仓储，tx 为已初始化的数据库事务管理器
func NewAgentRunRepository(tx *infra.TxManager) *AgentRunRepositoryImpl {
	return &AgentRunRepositoryImpl{TxManager: tx}
}

// UpsertAgentRun 写入运行记录；run_id 冲突时只刷新状态、最终文本、步数与结束时间
func (r *AgentRunRepositoryImpl) UpsertAgentRun(ctx context.Context, run *entity.AgentRun) error {
	row := model.AgentRun{
		RunId:          run.RunId,
		ConversationId: run.ConversationId,
		UserId:         run.UserId,
		Status:         string(run.Status),
		FinalText:      run.FinalText,
		Steps:          run.Steps,
		FinishedAt:     run.FinishedAt,
	}
	if err := r.DBWithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "run_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"status", "final_text", "steps", "finished_at"}),
		}).
		Create(&row).Error; err != nil {
		return fmt.Errorf("写入运行 %s: %w", run.RunId, err)
	}
	return nil
}

// SelectAgentRunById 按用户与运行 ID 查询运行记录，未命中返回 7003
func (r *AgentRunRepositoryImpl) SelectAgentRunById(ctx context.Context, userId, runId string) (*entity.AgentRun, error) {
	var run entity.AgentRun
	err := r.DBWithContext(ctx).Model(&model.AgentRun{}).
		Where("user_id = ? AND run_id = ?", userId, runId).
		Take(&run).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorx.ErrRunNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("查询运行 %s: %w", runId, err)
	}
	return &run, nil
}

// UpdateAgentRunTerminal 以运行实体更新终态字段，返回受影响行数
func (r *AgentRunRepositoryImpl) UpdateAgentRunTerminal(ctx context.Context, run *entity.AgentRun) (int64, error) {
	result := r.DBWithContext(ctx).
		Where("user_id = ? AND run_id = ? AND status = ?", run.UserId, run.RunId, string(enum.RunStatusRunning)).
		Updates(&model.AgentRun{
			Status:     string(run.Status),
			FinalText:  run.FinalText,
			Steps:      run.Steps,
			FinishedAt: run.FinishedAt,
		})
	if result.Error != nil {
		return 0, fmt.Errorf("更新运行 %s 终态: %w", run.RunId, result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateAgentRunCancelled 取消置终态：仅当该轮仍为 running 时写入 cancelled 与结束时间，返回受影响行数
func (r *AgentRunRepositoryImpl) UpdateAgentRunCancelled(ctx context.Context, run *entity.AgentRun) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.AgentRun{}).
		Where("user_id = ? AND run_id = ? AND status = ?", run.UserId, run.RunId, string(enum.RunStatusRunning)).
		Updates(&model.AgentRun{
			Status:     string(enum.RunStatusCancelled),
			FinishedAt: run.FinishedAt,
		})
	if result.Error != nil {
		return 0, fmt.Errorf("取消运行 %s: %w", run.RunId, result.Error)
	}
	return result.RowsAffected, nil
}

// UpdateAgentRunPartial 补写取消轮次的半截文本与步数：仅当状态为 cancelled 且 final_text 为空时生效
func (r *AgentRunRepositoryImpl) UpdateAgentRunPartial(ctx context.Context, run *entity.AgentRun) (int64, error) {
	result := r.DBWithContext(ctx).
		Where("user_id = ? AND run_id = ? AND status = ? AND final_text IS NULL", run.UserId, run.RunId, string(enum.RunStatusCancelled)).
		Updates(&model.AgentRun{
			FinalText: run.FinalText,
			Steps:     run.Steps,
		})
	if result.Error != nil {
		return 0, fmt.Errorf("补写运行 %s 半截文本: %w", run.RunId, result.Error)
	}
	return result.RowsAffected, nil
}
