package persistence

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

// TestTagDictionary_Genre 验证类型维度用 JSON_TABLE 展开 genres，且只过滤软删
func TestTagDictionary_Genre(t *testing.T) {
	db, mock := newTestDB(t)
	dict := NewTagDictionary(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"tag_value"}).
		AddRow("话剧").AddRow("音乐剧"))

	got, err := dict.ListTagValues(context.Background(), enum.TagDimensionGenre)
	if err != nil {
		t.Fatalf("查询类型标签失败: %v", err)
	}
	if !slices.Equal(got, []string{"话剧", "音乐剧"}) {
		t.Fatalf("类型标签扫描结果不符合预期: %+v", got)
	}
	if slices.Contains(got, "") {
		t.Fatalf("空取值应被过滤: %+v", got)
	}
	assertSQL(t, "`program`", "JSON_TABLE", "genres", "DISTINCT", "deleted = ?", "tag_value <> ''")
	if strings.Contains(lastSQL, "listed = 1") {
		t.Fatalf("标签字典不应过滤上下架状态: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestTagDictionary_Artist 验证艺人维度用 JSON_TABLE 展开 artists，且只过滤软删
func TestTagDictionary_Artist(t *testing.T) {
	db, mock := newTestDB(t)
	dict := NewTagDictionary(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"tag_value"}).
		AddRow("周深").AddRow("阿云嘎"))

	got, err := dict.ListTagValues(context.Background(), enum.TagDimensionArtist)
	if err != nil {
		t.Fatalf("查询艺人标签失败: %v", err)
	}
	if !slices.Equal(got, []string{"周深", "阿云嘎"}) {
		t.Fatalf("艺人标签扫描结果不符合预期: %+v", got)
	}
	assertSQL(t, "`program`", "JSON_TABLE", "artists", "DISTINCT", "deleted = ?", "tag_value <> ''")
	if strings.Contains(lastSQL, "listed = 1") {
		t.Fatalf("标签字典不应过滤上下架状态: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestTagDictionary_Venue 验证场馆维度按 venue 列去重，且只过滤软删
func TestTagDictionary_Venue(t *testing.T) {
	db, mock := newTestDB(t)
	dict := NewTagDictionary(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"tag_value"}).
		AddRow("上海大剧院").AddRow("北京音乐厅"))

	got, err := dict.ListTagValues(context.Background(), enum.TagDimensionVenue)
	if err != nil {
		t.Fatalf("查询场馆标签失败: %v", err)
	}
	if !slices.Equal(got, []string{"上海大剧院", "北京音乐厅"}) {
		t.Fatalf("场馆标签扫描结果不符合预期: %+v", got)
	}
	assertSQL(t, "`program`", "DISTINCT venue", "deleted = ?", "venue <> ''")
	if strings.Contains(lastSQL, "listed = 1") {
		t.Fatalf("标签字典不应过滤上下架状态: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestTagDictionary_City 验证城市维度按 city 列去重，且只过滤软删、排除空值
func TestTagDictionary_City(t *testing.T) {
	db, mock := newTestDB(t)
	dict := NewTagDictionary(infra.NewTxManager(db))

	mock.ExpectQuery(".*").WillReturnRows(sqlmock.NewRows([]string{"tag_value"}).
		AddRow("上海").AddRow("北京"))

	got, err := dict.ListTagValues(context.Background(), enum.TagDimensionCity)
	if err != nil {
		t.Fatalf("查询城市标签失败: %v", err)
	}
	if !slices.Equal(got, []string{"上海", "北京"}) {
		t.Fatalf("城市标签扫描结果不符合预期: %+v", got)
	}
	assertSQL(t, "`program`", "DISTINCT city", "deleted = ?", "city <> ''")
	if strings.Contains(lastSQL, "listed = 1") {
		t.Fatalf("标签字典不应过滤上下架状态: %s", lastSQL)
	}
	expectMet(t, mock)
}

// TestTagDictionary_InvalidDimension 验证非法维度不发 SQL 且返回错误
func TestTagDictionary_InvalidDimension(t *testing.T) {
	db, mock := newTestDB(t)
	dict := NewTagDictionary(infra.NewTxManager(db))

	if _, err := dict.ListTagValues(context.Background(), enum.TagDimension("unknown")); err == nil {
		t.Fatal("非法维度应返回错误")
	}
	if lastSQL != "" {
		t.Fatalf("非法维度不应发出 SQL: %s", lastSQL)
	}
	expectMet(t, mock)
}
