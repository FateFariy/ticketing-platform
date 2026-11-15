package persistence

import (
	"context"
	"fmt"

	"gorm.io/gorm/clause"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/persistence/model"
)

// UserPreferenceRepositoryImpl 基于 GORM 的 UserPreferenceRepository 实现
type UserPreferenceRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.UserPreferenceRepository = (*UserPreferenceRepositoryImpl)(nil)

// NewUserPreferenceRepository 构造偏好仓储，tx 为已初始化的数据库事务管理器
func NewUserPreferenceRepository(tx *infra.TxManager) *UserPreferenceRepositoryImpl {
	return &UserPreferenceRepositoryImpl{TxManager: tx}
}

// ListUserPreferenceByUser 按更新时间倒序列出用户偏好；limit <= 0 时返回空切片
func (r *UserPreferenceRepositoryImpl) ListUserPreferenceByUser(ctx context.Context, userId int64, limit int) ([]*entity.UserPreference, error) {
	if limit <= 0 {
		return []*entity.UserPreference{}, nil
	}
	facts := make([]*entity.UserPreference, 0)
	if err := r.DBWithContext(ctx).Model(&model.UserPreference{}).
		Where("user_id = ?", userId).
		Order("updated_at DESC").
		Limit(limit).
		Find(&facts).Error; err != nil {
		return nil, fmt.Errorf("查询用户 %d 偏好: %w", userId, err)
	}
	return facts, nil
}

// UpsertUserPreference 写入偏好；唯一键 (user_id, slot, value) 冲突时刷新用户原话与更新时间（槽位已体现极性，不更新）
func (r *UserPreferenceRepositoryImpl) UpsertUserPreference(ctx context.Context, preference *entity.UserPreference) error {
	row := model.UserPreference{
		PreferenceId: preference.PreferenceId,
		UserId:       preference.UserId,
		Schema:       preference.Schema,
		Slot:         string(preference.Slot),
		Value:        preference.Value,
		Polarity:     string(preference.Polarity),
		Content:      preference.Content,
	}
	if err := r.DBWithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}, {Name: "slot"}, {Name: "value"}},
			DoUpdates: clause.AssignmentColumns([]string{"content", "updated_at"}),
		}).
		Create(&row).Error; err != nil {
		return fmt.Errorf("写入用户 %d 偏好 %s=%s: %w", preference.UserId, preference.Slot, preference.Value, err)
	}
	return nil
}

// DeleteUserPreference 物理删除偏好；value 为空表示清空整个槽位，0 行视为删除成功
func (r *UserPreferenceRepositoryImpl) DeleteUserPreference(ctx context.Context, userId int64, slot enum.Slot, value string) (int64, error) {
	query := r.DBWithContext(ctx).Unscoped().
		Where("user_id = ? AND slot = ?", userId, slot)
	if value != "" {
		query = query.Where("value = ?", value)
	}
	result := query.Delete(&model.UserPreference{})
	if result.Error != nil {
		return 0, fmt.Errorf("删除用户 %d 偏好 %s=%s: %w", userId, slot, value, result.Error)
	}
	return result.RowsAffected, nil
}

// DeleteUserPreferenceById 按偏好 ID 与用户归属物理删除单条偏好，0 行视为删除成功
func (r *UserPreferenceRepositoryImpl) DeleteUserPreferenceById(ctx context.Context, userId int64, preferenceId string) (int64, error) {
	result := r.DBWithContext(ctx).Unscoped().
		Where("preference_id = ? AND user_id = ?", preferenceId, userId).
		Delete(&model.UserPreference{})
	if result.Error != nil {
		return 0, fmt.Errorf("删除用户 %d 偏好 %s: %w", userId, preferenceId, result.Error)
	}
	return result.RowsAffected, nil
}
