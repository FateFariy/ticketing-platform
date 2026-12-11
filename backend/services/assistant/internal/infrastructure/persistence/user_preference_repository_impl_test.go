package persistence

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// newUserPreference 构造一条偏好实体
func newUserPreference() *entity.UserPreference {
	return &entity.UserPreference{
		PreferenceId: "f-1",
		UserId:       1001,
		Schema:       "genre",
		Slot:         enum.SlotGenrePrefer,
		Value:        "话剧",
		Polarity:     enum.PreferencePolarityPrefer,
		Content:      "话剧",
	}
}

func TestDeleteUserPreference_WithValue(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE \(user_id = \? AND slot = \?\) AND value = \?.*`).
		WithArgs(1001, "genre_prefer", "话剧").
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		DeleteUserPreference(context.Background(), 1001, enum.SlotGenrePrefer, "话剧")
	if err != nil {
		t.Fatalf("删除偏好失败: %v", err)
	}
	if rows != 1 {
		t.Fatalf("期望受影响 1 行，实际 %d 行", rows)
	}
	// 物理删除：不得出现软删条件
	assertSQLContains(t, (*captured)[0], "DELETE FROM", "`user_preference`", "WHERE (user_id = ? AND slot = ?) AND value = ?")
	if strings.Contains((*captured)[0], "`deleted`") {
		t.Fatalf("物理删除不应带软删条件，实际: %s", (*captured)[0])
	}
}

func TestDeleteUserPreference_WithoutValue(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE user_id = \? AND slot = \?.*`).
		WithArgs(1001, "genre_prefer").
		WillReturnResult(sqlmock.NewResult(0, 3))

	rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		DeleteUserPreference(context.Background(), 1001, enum.SlotGenrePrefer, "")
	if err != nil {
		t.Fatalf("清空槽位失败: %v", err)
	}
	if rows != 3 {
		t.Fatalf("期望受影响 3 行，实际 %d 行", rows)
	}
	sql := (*captured)[0]
	assertSQLContains(t, sql, "DELETE FROM", "user_id = ? AND slot = ?")
	if strings.Contains(sql, "value = ?") {
		t.Fatalf("value 为空时不应追加 value 条件，实际: %s", sql)
	}
}

func TestDeleteUserPreference_ZeroRowIsSuccess(t *testing.T) {
	db, mock, _ := newMockDB(t)
	mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE \(user_id = \? AND slot = \?\) AND value = \?.*`).
		WithArgs(1001, "artist_avoid", "某艺人").
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		DeleteUserPreference(context.Background(), 1001, enum.SlotArtistAvoid, "某艺人")
	if err != nil {
		t.Fatalf("0 行删除应视为成功，实际错误: %v", err)
	}
	if rows != 0 {
		t.Fatalf("期望受影响 0 行，实际 %d 行", rows)
	}
}

func TestDeleteUserPreferenceById(t *testing.T) {
	tests := []struct {
		name         string
		userId       int64
		preferenceId string
		rows         int64
	}{
		{name: "本人单条删除命中", userId: 1001, preferenceId: "f-1", rows: 1},
		{name: "他人偏好不影响", userId: 1002, preferenceId: "f-1", rows: 0},
		{name: "不存在的偏好幂等成功", userId: 1001, preferenceId: "f-missing", rows: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, captured := newMockDB(t)
			mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE .*preference_id = \? AND user_id = \?.*`).
				WithArgs(tt.preferenceId, tt.userId).
				WillReturnResult(sqlmock.NewResult(0, tt.rows))

			rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
				DeleteUserPreferenceById(context.Background(), tt.userId, tt.preferenceId)
			if err != nil {
				t.Fatalf("按 ID 删除偏好失败: %v", err)
			}
			if rows != tt.rows {
				t.Fatalf("期望受影响 %d 行，实际 %d 行", tt.rows, rows)
			}
			sql := (*captured)[0]
			assertSQLContains(t, sql, "DELETE FROM", "`user_preference`", "preference_id = ?", "user_id = ?")
			if strings.Contains(sql, "`deleted`") {
				t.Fatalf("物理删除不应带软删条件，实际: %s", sql)
			}
		})
	}
}

func TestUpsertUserPreference_ConflictColumns(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(`INSERT INTO .*user_preference.* ON DUPLICATE KEY UPDATE .*`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			"f-1", int64(1001), "genre", "genre_prefer", "话剧", "prefer", "话剧").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := NewUserPreferenceRepository(infra.NewTxManager(db)).UpsertUserPreference(context.Background(), newUserPreference()); err != nil {
		t.Fatalf("写入偏好失败: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
	}
	sql := (*captured)[0]
	assertSQLContains(t, sql, "INSERT INTO", "`user_preference`", "ON DUPLICATE KEY UPDATE")
	for _, column := range []string{"`content`", "`updated_at`"} {
		if !strings.Contains(sql, column+"=") {
			t.Fatalf("冲突更新缺少列 %s，实际: %s", column, sql)
		}
	}
	if strings.Contains(sql, "`polarity`=") {
		t.Fatalf("槽位已体现极性，冲突更新不应包含 polarity，实际: %s", sql)
	}
}

// TestListUserPreferenceByUser_ScansContent 断言列表查询把 content 扫进字段，空串表示未记录
func TestListUserPreferenceByUser_ScansContent(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{
		"preference_id", "user_id", "schema", "slot", "value", "polarity", "content",
	}).
		AddRow("f-1", 1001, "genre", "genre_prefer", "悬疑", "prefer", "悬疑剧").
		AddRow("f-2", 1001, "genre", "genre_avoid", "恐怖", "avoid", ""))

	facts, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		ListUserPreferenceByUser(context.Background(), 1001, 10)
	if err != nil {
		t.Fatalf("查询用户偏好失败: %v", err)
	}
	if len(facts) != 2 {
		t.Fatalf("期望 2 条偏好，实际 %d 条", len(facts))
	}
	if facts[0].Content != "悬疑剧" {
		t.Fatalf("应扫出用户原话，实际: %+v", facts[0])
	}
	if facts[0].Value != "悬疑" {
		t.Fatalf("规范值扫描不符: %+v", facts[0])
	}
	if facts[1].Content != "" {
		t.Fatalf("空串应扫为空原话，实际: %+v", facts[1])
	}
	assertSQLContains(t, (*captured)[0], "SELECT", "`user_preference`", "user_id = ?", "ORDER BY updated_at DESC", "LIMIT ?")
}
