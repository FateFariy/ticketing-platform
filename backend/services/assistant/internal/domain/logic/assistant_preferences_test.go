package logic

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// preferenceTestRepo 偏好仓储替身，记录查询与删除入参
type preferenceTestRepo struct {
	userId int64
	limit  int
	list   []*entity.UserPreference
	err    error

	deleteUserId        int64    // 按 ID 删除时的用户入参
	deletePreferenceIds []string // 按 ID 删除时的偏好 ID 入参
	deleted             int64    // 按 ID 删除预设受影响行数
	deleteErr           error    // 按 ID 删除预设错误
}

var _ adapter.UserPreferenceRepository = (*preferenceTestRepo)(nil)

func (r *preferenceTestRepo) ListUserPreferenceByUser(_ context.Context, userId int64, limit int) ([]*entity.UserPreference, error) {
	r.userId = userId
	r.limit = limit
	return r.list, r.err
}

func (r *preferenceTestRepo) UpsertUserPreferences(context.Context, []*entity.UserPreference) error {
	return nil
}

func (r *preferenceTestRepo) DeleteUserPreferenceBySlot(context.Context, int64, enum.Slot, string) (int64, error) {
	return 0, nil
}

func (r *preferenceTestRepo) DeleteUserPreferenceByIds(_ context.Context, userId int64, preferenceIds ...string) (int64, error) {
	r.deleteUserId = userId
	r.deletePreferenceIds = preferenceIds
	return r.deleted, r.deleteErr
}

// TestAssistantListPreferences 断言按身份与条数读取偏好，记忆关闭时仍可用
func TestAssistantListPreferences(t *testing.T) {
	f := newLogicFixture()
	repo := &preferenceTestRepo{list: []*entity.UserPreference{
		{PreferenceId: "p-1", UserId: 1001, Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
	}}
	// 记忆开关关闭：读取端口为 nil，查看通道不受影响
	f.logic.memory = nil
	f.logic.preferences = repo

	list, err := f.logic.ListPreferences(context.Background(), 1001, 7)
	if err != nil {
		t.Fatalf("查询偏好失败: %v", err)
	}
	if repo.userId != 1001 || repo.limit != 7 {
		t.Fatalf("偏好查询入参不符: userId=%d limit=%d", repo.userId, repo.limit)
	}
	if len(list) != 1 || list[0].PreferenceId != "p-1" {
		t.Fatalf("偏好列表不符: %+v", list)
	}
}

// TestAssistantListPreferencesEmpty 断言无数据返回空切片，仓储未装配时也返回空切片
func TestAssistantListPreferencesEmpty(t *testing.T) {
	t.Run("仓储返回空", func(t *testing.T) {
		f := newLogicFixture()
		f.logic.preferences = &preferenceTestRepo{list: []*entity.UserPreference{}}

		list, err := f.logic.ListPreferences(context.Background(), 1001, 10)
		if err != nil {
			t.Fatalf("查询偏好失败: %v", err)
		}
		if list == nil || len(list) != 0 {
			t.Fatalf("无数据应返回空切片: %+v", list)
		}
	})

	t.Run("仓储未装配", func(t *testing.T) {
		f := newLogicFixture()

		list, err := f.logic.ListPreferences(context.Background(), 1001, 10)
		if err != nil {
			t.Fatalf("查询偏好失败: %v", err)
		}
		if list == nil || len(list) != 0 {
			t.Fatalf("仓储未装配应返回空切片: %+v", list)
		}
	})
}

// TestAssistantListPreferencesError 断言仓储错误向上返回
func TestAssistantListPreferencesError(t *testing.T) {
	f := newLogicFixture()
	f.logic.preferences = &preferenceTestRepo{err: errors.New("查询失败")}

	if _, err := f.logic.ListPreferences(context.Background(), 1001, 10); err == nil {
		t.Fatal("仓储错误应向上返回")
	}
}

// TestAssistantDeleteUserPreferences 断言按用户与多个偏好 ID 调用仓储并原样返回行数，不传 ID 即清空
func TestAssistantDeleteUserPreferences(t *testing.T) {
	tests := []struct {
		name     string
		ids      []string
		deleted  int64
		wantRows int64
	}{
		{name: "批量删除多个", ids: []string{"p-1", "p-2", "p-3"}, deleted: 3, wantRows: 3},
		{name: "单条即传一个 ID", ids: []string{"p-1"}, deleted: 1, wantRows: 1},
		{name: "目标不存在幂等", ids: []string{"p-missing"}, deleted: 0, wantRows: 0},
		{name: "不传 ID 即清空全部", ids: nil, deleted: 9, wantRows: 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newLogicFixture()
			repo := &preferenceTestRepo{deleted: tt.deleted}
			f.logic.preferences = repo

			deleted, err := f.logic.DeleteUserPreferences(context.Background(), 1001, tt.ids...)
			if err != nil {
				t.Fatalf("批量删除偏好失败: %v", err)
			}
			if deleted != tt.wantRows {
				t.Fatalf("删除行数不符: %d", deleted)
			}
			if repo.deleteUserId != 1001 {
				t.Fatalf("用户入参不符: userId=%d", repo.deleteUserId)
			}
			if !reflect.DeepEqual(repo.deletePreferenceIds, tt.ids) {
				t.Fatalf("偏好 ID 入参不符: got=%v want=%v", repo.deletePreferenceIds, tt.ids)
			}
		})
	}
}

// TestAssistantDeleteUserPreferencesWithoutRepo 断言仓储未装配时返回 0 且无错误
func TestAssistantDeleteUserPreferencesWithoutRepo(t *testing.T) {
	f := newLogicFixture()

	deleted, err := f.logic.DeleteUserPreferences(context.Background(), 1001, "p-1", "p-2")
	if err != nil {
		t.Fatalf("仓储未装配不应报错: %v", err)
	}
	if deleted != 0 {
		t.Fatalf("仓储未装配应返回 0 行: %d", deleted)
	}
}

// TestAssistantDeleteUserPreferencesError 断言仓储错误向上返回
func TestAssistantDeleteUserPreferencesError(t *testing.T) {
	f := newLogicFixture()
	f.logic.preferences = &preferenceTestRepo{deleteErr: errors.New("删除失败")}

	if _, err := f.logic.DeleteUserPreferences(context.Background(), 1001, "p-1"); err == nil {
		t.Fatal("仓储错误应向上返回")
	}
}
