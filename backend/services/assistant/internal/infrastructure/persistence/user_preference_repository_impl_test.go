package persistence

import (
	"context"
	"database/sql/driver"
	"errors"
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

func TestDeleteUserPreferenceBySlot_WithValue(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE \(user_id = \? AND slot = \?\) AND value = \?.*`).
		WithArgs(1001, "genre_prefer", "话剧").
		WillReturnResult(sqlmock.NewResult(0, 1))

	rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		DeleteUserPreferenceBySlot(context.Background(), 1001, enum.SlotGenrePrefer, "话剧")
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

func TestDeleteUserPreferenceBySlot_WithoutValue(t *testing.T) {
	db, mock, captured := newMockDB(t)
	mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE user_id = \? AND slot = \?.*`).
		WithArgs(1001, "genre_prefer").
		WillReturnResult(sqlmock.NewResult(0, 3))

	rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		DeleteUserPreferenceBySlot(context.Background(), 1001, enum.SlotGenrePrefer, "")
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

func TestDeleteUserPreferenceBySlot_ZeroRowIsSuccess(t *testing.T) {
	db, mock, _ := newMockDB(t)
	mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE \(user_id = \? AND slot = \?\) AND value = \?.*`).
		WithArgs(1001, "artist_avoid", "某艺人").
		WillReturnResult(sqlmock.NewResult(0, 0))

	rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		DeleteUserPreferenceBySlot(context.Background(), 1001, enum.SlotArtistAvoid, "某艺人")
	if err != nil {
		t.Fatalf("0 行删除应视为成功，实际错误: %v", err)
	}
	if rows != 0 {
		t.Fatalf("期望受影响 0 行，实际 %d 行", rows)
	}
}

func TestDeleteUserPreference_ByIds(t *testing.T) {
	tests := []struct {
		name         string
		userId       int64
		preferenceId []string
		rows         int64
	}{
		{name: "本人单条删除命中", userId: 1001, preferenceId: []string{"f-1"}, rows: 1},
		{name: "他人偏好不影响", userId: 1002, preferenceId: []string{"f-1"}, rows: 0},
		{name: "多条按 ID 一次删除", userId: 1001, preferenceId: []string{"f-1", "f-2"}, rows: 2},
		{name: "不存在的偏好幂等成功", userId: 1001, preferenceId: []string{"f-missing"}, rows: 0},
		{name: "空串按 ID 原样删除", userId: 1001, preferenceId: []string{""}, rows: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, captured := newMockDB(t)
			args := make([]driver.Value, 0, len(tt.preferenceId)+1)
			args = append(args, tt.userId)
			for _, id := range tt.preferenceId {
				args = append(args, id)
			}
			mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE user_id = \? AND preference_id IN \(.*\).*`).
				WithArgs(args...).
				WillReturnResult(sqlmock.NewResult(0, tt.rows))

			rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
				DeleteUserPreferenceByIds(context.Background(), tt.userId, tt.preferenceId...)
			if err != nil {
				t.Fatalf("按 ID 删除偏好失败: %v", err)
			}
			if rows != tt.rows {
				t.Fatalf("期望受影响 %d 行，实际 %d 行", tt.rows, rows)
			}
			sql := (*captured)[0]
			assertSQLContains(t, sql, "DELETE FROM", "`user_preference`", "user_id = ?", "preference_id IN (")
			if strings.Contains(sql, "`deleted`") {
				t.Fatalf("物理删除不应带软删条件，实际: %s", sql)
			}
		})
	}
}

// secondUserPreference 构造第二条偏好，用于批量写入断言
func secondUserPreference() *entity.UserPreference {
	preference := newUserPreference()
	preference.PreferenceId = "f-2"
	preference.Slot = enum.SlotGenreAvoid
	preference.Value = "恐怖"
	preference.Polarity = enum.PreferencePolarityAvoid
	preference.Content = "我害怕恐怖片"
	return preference
}

func TestUpsertUserPreferences_OneStatement(t *testing.T) {
	db, mock, captured := newMockDB(t)
	args := make([]driver.Value, 0, 20)
	for _, preference := range []*entity.UserPreference{newUserPreference(), secondUserPreference()} {
		args = append(args, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			preference.PreferenceId, preference.UserId, string(preference.Schema), string(preference.Slot),
			preference.Value, string(preference.Polarity), preference.Content)
	}
	mock.ExpectExec(`INSERT INTO .*user_preference.* ON DUPLICATE KEY UPDATE .*`).
		WithArgs(args...).
		WillReturnResult(sqlmock.NewResult(0, 2))

	preferences := []*entity.UserPreference{newUserPreference(), secondUserPreference()}
	if err := NewUserPreferenceRepository(infra.NewTxManager(db)).UpsertUserPreferences(context.Background(), preferences); err != nil {
		t.Fatalf("批量写入偏好失败: %v", err)
	}
	if len(*captured) != 1 {
		t.Fatalf("批量写入应为一条 SQL，实际 %d 条: %+v", len(*captured), *captured)
	}
	sql := (*captured)[0]
	assertSQLContains(t, sql, "INSERT INTO", "`user_preference`", "ON DUPLICATE KEY UPDATE")
	for _, column := range []string{"`content`", "`updated_at`"} {
		if !strings.Contains(sql, column+"=") {
			t.Fatalf("冲突更新缺少列 %s，实际: %s", column, sql)
		}
	}
	for _, column := range []string{"`polarity`", "`schema`"} {
		if strings.Contains(sql, column+"=") {
			t.Fatalf("槽位与槽位族已体现极性，冲突更新不应包含 %s，实际: %s", column, sql)
		}
	}
}

func TestUpsertUserPreferences_EmptySliceSkipsSQL(t *testing.T) {
	db, mock, captured := newMockDB(t)

	if err := NewUserPreferenceRepository(infra.NewTxManager(db)).UpsertUserPreferences(context.Background(), nil); err != nil {
		t.Fatalf("空列表写入应成功: %v", err)
	}
	if len(*captured) != 0 {
		t.Fatalf("空列表不应执行 SQL，实际: %+v", *captured)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("不应有未满足的数据库预期: %v", err)
	}
}

func TestUpsertUserPreferences_DBError(t *testing.T) {
	db, mock, _ := newMockDB(t)
	mock.ExpectExec(`INSERT INTO .*user_preference.* ON DUPLICATE KEY UPDATE .*`).
		WillReturnError(errors.New("db down"))

	err := NewUserPreferenceRepository(infra.NewTxManager(db)).
		UpsertUserPreferences(context.Background(), []*entity.UserPreference{newUserPreference()})
	if err == nil || !strings.Contains(err.Error(), "批量写入 1 条偏好") {
		t.Fatalf("批量写入错误应保留上下文与错误链: %v", err)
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

// TestDeleteUserPreference_ClearAll 断言不传 ID 时按用户物理清空：只带 user_id 条件，且返回真实受影响行数
func TestDeleteUserPreference_ClearAll(t *testing.T) {
	tests := []struct {
		name   string
		userId int64
		rows   int64
	}{
		{name: "命中九条偏好", userId: 1001, rows: 9},
		{name: "无偏好幂等", userId: 1002, rows: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, captured := newMockDB(t)
			mock.ExpectExec(`DELETE FROM .*user_preference.* WHERE user_id = \?.*`).
				WithArgs(tt.userId).
				WillReturnResult(sqlmock.NewResult(0, tt.rows))

			rows, err := NewUserPreferenceRepository(infra.NewTxManager(db)).
				DeleteUserPreferenceByIds(context.Background(), tt.userId)
			if err != nil {
				t.Fatalf("清空用户偏好失败: %v", err)
			}
			if rows != tt.rows {
				t.Fatalf("期望受影响 %d 行，实际 %d 行", tt.rows, rows)
			}
			if len(*captured) != 1 {
				t.Fatalf("期望 1 条 SQL，实际 %d 条", len(*captured))
			}
			sql := (*captured)[0]
			assertSQLContains(t, sql, "DELETE FROM", "`user_preference`", "user_id = ?")
			// Unscoped 物理删除不得带软删条件，也不得退化为按单条或槽位删除
			for _, forbidden := range []string{"`deleted`", "slot = ?", "preference_id = ?"} {
				if strings.Contains(sql, forbidden) {
					t.Fatalf("清空 SQL 不应包含 %q，实际: %s", forbidden, sql)
				}
			}
		})
	}
}
