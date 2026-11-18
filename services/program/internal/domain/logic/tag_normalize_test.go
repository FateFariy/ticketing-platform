package logic

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

// tagDictionaryFake 按维度返回预设取值并记录调用次数
type tagDictionaryFake struct {
	values map[enum.TagDimension][]string // 维度 → 目录取值
	calls  map[enum.TagDimension]int      // 维度 → 读取次数
	err    error                          // 非 nil 时读取失败
}

var _ adapter.TagDictionary = (*tagDictionaryFake)(nil)

// ListTagValues 返回预设取值或注入错误
func (f *tagDictionaryFake) ListTagValues(_ context.Context, dimension enum.TagDimension) ([]string, error) {
	if f.calls == nil {
		f.calls = make(map[enum.TagDimension]int)
	}
	f.calls[dimension]++
	if f.err != nil {
		return nil, f.err
	}
	return f.values[dimension], nil
}

// TestMatchTagCandidates 表驱动覆盖整串命中、双向包含、多候选排序、截断与无候选
func TestMatchTagCandidates(t *testing.T) {
	cases := []struct {
		name    string
		request string
		values  []string
		want    []string
	}{
		{
			name:    "整串命中优先",
			request: "话剧",
			values:  []string{"话剧社", "话剧"},
			want:    []string{"话剧", "话剧社"},
		},
		{
			name:    "取值包含请求",
			request: "恐怖",
			values:  []string{"恐怖片", "喜剧"},
			want:    []string{"恐怖片"},
		},
		{
			name:    "请求包含取值",
			request: "恐怖片",
			values:  []string{"恐怖", "喜剧"},
			want:    []string{"恐怖"},
		},
		{
			name:    "多候选按长度差排序",
			request: "悬疑",
			values:  []string{"悬疑电影", "悬疑剧", "悬疑", "喜剧"},
			want:    []string{"悬疑", "悬疑剧", "悬疑电影"},
		},
		{
			name:    "超过三候选截断",
			request: "剧",
			values:  []string{"歌剧", "舞剧", "话剧", "音乐剧"},
			want:    []string{"歌剧", "舞剧", "话剧"},
		},
		{
			name:    "忽略大小写命中",
			request: "musical",
			values:  []string{"Musical", "Opera"},
			want:    []string{"Musical"},
		},
		{
			name:    "空白取值被过滤",
			request: "话剧",
			values:  []string{" 话剧 ", "", "   "},
			want:    []string{"话剧"},
		},
		{
			name:    "无候选返回空",
			request: "相声",
			values:  []string{"话剧", "音乐剧"},
			want:    []string{},
		},
		{
			name:    "空白请求返回空",
			request: "   ",
			values:  []string{"话剧"},
			want:    []string{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := matchTagCandidates(c.request, c.values)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("候选不符:\n got  %+v\n want %+v", got, c.want)
			}
		})
	}
}

// TestNormalizeTags_Cache 断言同维度在过期前命中缓存、过期后重新读取，维度间互不影响
func TestNormalizeTags_Cache(t *testing.T) {
	now := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
		enum.TagDimensionGenre: {"话剧"},
		enum.TagDimensionVenue: {"上海大剧院"},
	}}
	normalizer := NewTagNormalize(dictionary, time.Minute, func() time.Time { return now })
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := normalizer.NormalizeTags(ctx, enum.TagDimensionGenre, []string{"话剧"}); err != nil {
			t.Fatalf("归一失败: %v", err)
		}
	}
	if got := dictionary.calls[enum.TagDimensionGenre]; got != 1 {
		t.Fatalf("过期前应命中缓存，读取次数应为 1，实际 %d", got)
	}

	if _, err := normalizer.NormalizeTags(ctx, enum.TagDimensionVenue, []string{"上海大剧院"}); err != nil {
		t.Fatalf("归一失败: %v", err)
	}
	if got := dictionary.calls[enum.TagDimensionVenue]; got != 1 {
		t.Fatalf("不同维度应独立读取，实际 %d", got)
	}

	now = now.Add(time.Minute + time.Second)
	if _, err := normalizer.NormalizeTags(ctx, enum.TagDimensionGenre, []string{"话剧"}); err != nil {
		t.Fatalf("归一失败: %v", err)
	}
	if got := dictionary.calls[enum.TagDimensionGenre]; got != 2 {
		t.Fatalf("过期后应重新读取，读取次数应为 2，实际 %d", got)
	}
}

// TestNormalizeTags_DictionaryError 断言字典读取失败向上传递
func TestNormalizeTags_DictionaryError(t *testing.T) {
	dictionary := &tagDictionaryFake{err: errors.New("db down")}
	normalizer := NewTagNormalize(dictionary, time.Minute, nil)

	if _, err := normalizer.NormalizeTags(context.Background(), enum.TagDimensionGenre, []string{"话剧"}); err == nil {
		t.Fatal("字典读取失败应返回错误")
	}
}

// TestNormalizeTags_NoCandidate 断言无候选时返回成功与非 nil 空切片
func TestNormalizeTags_NoCandidate(t *testing.T) {
	dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
		enum.TagDimensionArtist: {"周深"},
	}}
	normalizer := NewTagNormalize(dictionary, time.Minute, nil)

	got, err := normalizer.NormalizeTags(context.Background(), enum.TagDimensionArtist, []string{"五月天"})
	if err != nil {
		t.Fatalf("无候选不应返回错误: %v", err)
	}
	if len(got) != 1 || got[0] == nil || len(got[0]) != 0 {
		t.Fatalf("无候选应返回等长的空切片，实际 %+v", got)
	}
}

// TestNormalizeTags_Batch 表驱动覆盖批量逐值返回、单值零候选、空入参与维度非法整体报错
func TestNormalizeTags_Batch(t *testing.T) {
	cases := []struct {
		name      string // 用例名
		dimension enum.TagDimension
		values    []string
		want      [][]string
		wantCalls int  // 维度取值集合读取次数
		wantErr   bool // 是否期望整体报错
	}{
		{
			name:      "批量逐值返回等长候选",
			dimension: enum.TagDimensionGenre,
			values:    []string{"悬疑剧", "话剧", "不存在的类型"},
			want:      [][]string{{"悬疑剧"}, {"话剧"}, {}},
			wantCalls: 1,
		},
		{
			name:      "空入参返回空切片",
			dimension: enum.TagDimensionGenre,
			values:    []string{},
			want:      [][]string{},
		},
		{
			name:      "维度非法整体报错且不读字典",
			dimension: enum.TagDimension("unknown"),
			values:    []string{"话剧"},
			wantErr:   true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
				enum.TagDimensionGenre: {"悬疑剧", "话剧", "音乐剧"},
			}}
			normalizer := NewTagNormalize(dictionary, time.Minute, nil)

			got, err := normalizer.NormalizeTags(context.Background(), c.dimension, c.values)
			if c.wantErr {
				if err == nil {
					t.Fatal("非法维度应返回错误")
				}
				if got != nil {
					t.Fatalf("非法维度不应返回候选: %+v", got)
				}
			} else {
				if err != nil {
					t.Fatalf("归一失败: %v", err)
				}
				if !reflect.DeepEqual(got, c.want) {
					t.Fatalf("批量候选不符:\n got  %+v\n want %+v", got, c.want)
				}
			}
			if calls := dictionary.calls[c.dimension]; calls != c.wantCalls {
				t.Fatalf("字典读取次数应为 %d，实际 %d", c.wantCalls, calls)
			}
		})
	}
}

// TestNormalizeTags_City 断言城市维度可归一，且同维度批量复用进程内缓存
func TestNormalizeTags_City(t *testing.T) {
	dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
		enum.TagDimensionCity: {"上海", "北京"},
	}}
	normalizer := NewTagNormalize(dictionary, time.Minute, nil)
	ctx := context.Background()

	got, err := normalizer.NormalizeTags(ctx, enum.TagDimensionCity, []string{"上海市", "北京"})
	if err != nil {
		t.Fatalf("城市归一失败: %v", err)
	}
	if want := [][]string{{"上海"}, {"北京"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("城市候选不符:\n got  %+v\n want %+v", got, want)
	}

	if _, err = normalizer.NormalizeTags(ctx, enum.TagDimensionCity, []string{"上海市"}); err != nil {
		t.Fatalf("城市归一失败: %v", err)
	}
	if calls := dictionary.calls[enum.TagDimensionCity]; calls != 1 {
		t.Fatalf("同维度批量应命中缓存，读取次数应为 1，实际 %d", calls)
	}
}
