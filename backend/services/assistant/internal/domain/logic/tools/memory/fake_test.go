package memory

import (
	"context"
	"errors"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// memoryDeleted 记录一次按槽位删除的入参
type memoryDeleted struct {
	slot  enum.Slot
	value string
}

// memoryFakeRepo 偏好仓储替身：记录写入与删除，可注入存量、错误与删除行数
type memoryFakeRepo struct {
	data         []*entity.UserPreference // 存量偏好
	listErr      error                    // 非 nil 时读取失败
	upsertErr    error                    // 非 nil 时写入失败
	upsertFailOn map[string]bool          // 取值 → 该条写入失败
	deleteErr    error                    // 非 nil 时删除失败
	deleteRows   int64                    // 删除受影响行数
	upserts      []*entity.UserPreference // 写入记录
	deletes      []memoryDeleted          // 删除记录
}

var _ adapter.UserPreferenceRepository = (*memoryFakeRepo)(nil)

// ListUserPreferenceByUser 返回预设存量或注入错误
func (f *memoryFakeRepo) ListUserPreferenceByUser(_ context.Context, _ int64, _ int) ([]*entity.UserPreference, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.data, nil
}

// UpsertUserPreference 记录写入或返回注入错误
func (f *memoryFakeRepo) UpsertUserPreference(_ context.Context, fact *entity.UserPreference) error {
	if f.upsertErr != nil {
		return f.upsertErr
	}
	if f.upsertFailOn[fact.Value] {
		return errors.New("upsert failed")
	}
	f.upserts = append(f.upserts, fact)
	return nil
}

// DeleteUserPreference 记录删除或返回注入错误
func (f *memoryFakeRepo) DeleteUserPreference(_ context.Context, _ int64, slot enum.Slot, value string) (int64, error) {
	f.deletes = append(f.deletes, memoryDeleted{slot: slot, value: value})
	if f.deleteErr != nil {
		return 0, f.deleteErr
	}
	return f.deleteRows, nil
}

// DeleteUserPreferenceById 写入链路不按 ID 删除
func (f *memoryFakeRepo) DeleteUserPreferenceById(_ context.Context, _ int64, _ string) (int64, error) {
	return 0, nil
}

// testDraft 构造偏好草案
func testDraft(slot enum.Slot, value string, polarity enum.PreferencePolarity) *PreferenceDraft {
	return &PreferenceDraft{Slot: slot, Value: value, Polarity: polarity}
}
