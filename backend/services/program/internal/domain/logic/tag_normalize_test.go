package logic

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// tagDictionaryFake 按维度返回预设取值并记录调用次数
type tagDictionaryFake struct {
	values map[enum.TagDimension][]string // 维度 → 目录取值
	calls  map[enum.TagDimension]int      // 维度 → 读取次数
	err    error                          // 所有维度的读取错误
	errs   map[enum.TagDimension]error    // 指定维度的读取错误
}

var _ adapter.TagDictionary = (*tagDictionaryFake)(nil)

// ListTagValues 返回预设取值或注入错误
func (f *tagDictionaryFake) ListTagValues(_ context.Context, dimension enum.TagDimension) ([]string, error) {
	if f.calls == nil {
		f.calls = make(map[enum.TagDimension]int)
	}
	f.calls[dimension]++
	if err := f.errs[dimension]; err != nil {
		return nil, err
	}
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

// TestNormalizeTags_DictionaryErrorFailsItem 断言字典失败只让该组结果带 Err，不让整批报错
func TestNormalizeTags_DictionaryErrorFailsItem(t *testing.T) {
	dictionary := &tagDictionaryFake{err: errors.New("db down")}
	normalizer := NewTagNormalize(dictionary)
	items := []*vo.TagNormalizeItem{{Dimension: enum.TagDimensionGenre, Values: []string{"话剧"}}}

	results, err := normalizer.NormalizeTags(context.Background(), items)
	if err != nil {
		t.Fatalf("单组失败不应让整批报错: %v", err)
	}
	if len(results) != 1 || results[0].Err != "db down" {
		t.Fatalf("字典失败应只标记该组 Err: %+v", results)
	}
}

// TestNormalizeTags_NoCandidate 断言无候选时该组返回成功与非 nil 空切片
func TestNormalizeTags_NoCandidate(t *testing.T) {
	dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
		enum.TagDimensionArtist: {"周深"},
	}}
	normalizer := NewTagNormalize(dictionary)
	items := []*vo.TagNormalizeItem{{Dimension: enum.TagDimensionArtist, Values: []string{"五月天"}}}

	results, err := normalizer.NormalizeTags(context.Background(), items)
	if err != nil {
		t.Fatalf("无候选不应返回错误: %v", err)
	}
	want := []*vo.TagNormalizeItemResult{{
		Dimension:  enum.TagDimensionArtist,
		Candidates: [][]string{{}},
	}}
	if !reflect.DeepEqual(results, want) {
		t.Fatalf("无候选应返回等长的空切片:\n got  %+v\n want %+v", results, want)
	}
}

// TestNormalizeTags_Batch 表驱动覆盖批量逐值返回、空入参与维度非法整体报错
func TestNormalizeTags_Batch(t *testing.T) {
	cases := []struct {
		name      string
		dimension enum.TagDimension
		values    []string
		want      [][]string
		wantCalls int
		wantErr   string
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
			name:      "维度非法只标记该项且不读字典",
			dimension: enum.TagDimension("unknown"),
			values:    []string{"话剧"},
			wantErr:   "标签归一不支持的维度: \"unknown\"",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
				enum.TagDimensionGenre: {"悬疑剧", "话剧", "音乐剧"},
			}}
			normalizer := NewTagNormalize(dictionary)
			items := []*vo.TagNormalizeItem{{Dimension: c.dimension, Values: c.values}}

			results, err := normalizer.NormalizeTags(context.Background(), items)
			if c.wantErr != "" {
				if err != nil {
					t.Fatalf("单组失败不应让整批报错: %v", err)
				}
				want := []*vo.TagNormalizeItemResult{{Dimension: c.dimension, Err: c.wantErr}}
				if !reflect.DeepEqual(results, want) {
					t.Fatalf("非法维度应只标记该项:\n got  %+v\n want %+v", results, want)
				}
			} else {
				if err != nil {
					t.Fatalf("归一失败: %v", err)
				}
				want := []*vo.TagNormalizeItemResult{{Dimension: c.dimension, Candidates: c.want}}
				if !reflect.DeepEqual(results, want) {
					t.Fatalf("批量候选不符:\n got  %+v\n want %+v", results, want)
				}
			}
			if calls := dictionary.calls[c.dimension]; calls != c.wantCalls {
				t.Fatalf("字典读取次数应为 %d，实际 %d", c.wantCalls, calls)
			}
		})
	}
}

// TestNormalizeTags_MultipleItems 断言多维度按请求组顺序返回，且每个维度只读一次字典
func TestNormalizeTags_MultipleItems(t *testing.T) {
	dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
		enum.TagDimensionGenre: {"悬疑剧", "话剧"},
		enum.TagDimensionVenue: {"上海大剧院"},
		enum.TagDimensionCity:  {"上海", "北京"},
	}}
	normalizer := NewTagNormalize(dictionary)
	items := []*vo.TagNormalizeItem{
		{Dimension: enum.TagDimensionGenre, Values: []string{"悬疑剧", "相声"}},
		{Dimension: enum.TagDimensionVenue, Values: []string{"上海大剧院"}},
		{Dimension: enum.TagDimensionCity, Values: []string{"上海市"}},
	}

	results, err := normalizer.NormalizeTags(context.Background(), items)
	if err != nil {
		t.Fatalf("多维度归一失败: %v", err)
	}
	want := []*vo.TagNormalizeItemResult{
		{Dimension: enum.TagDimensionGenre, Candidates: [][]string{{"悬疑剧"}, {}}},
		{Dimension: enum.TagDimensionVenue, Candidates: [][]string{{"上海大剧院"}}},
		{Dimension: enum.TagDimensionCity, Candidates: [][]string{{"上海"}}},
	}
	if !reflect.DeepEqual(results, want) {
		t.Fatalf("多维度结果不符:\n got  %+v\n want %+v", results, want)
	}
	for _, dimension := range []enum.TagDimension{
		enum.TagDimensionGenre, enum.TagDimensionVenue, enum.TagDimensionCity,
	} {
		if calls := dictionary.calls[dimension]; calls != 1 {
			t.Fatalf("维度 %s 字典读取次数应为 1，实际 %d", dimension, calls)
		}
	}
}

// TestNormalizeTags_ItemErrorIsolated 断言一个维度字典失败不影响同批其他维度
func TestNormalizeTags_ItemErrorIsolated(t *testing.T) {
	dictionary := &tagDictionaryFake{
		values: map[enum.TagDimension][]string{enum.TagDimensionVenue: {"上海大剧院"}},
		errs:   map[enum.TagDimension]error{enum.TagDimensionGenre: errors.New("db down")},
	}
	normalizer := NewTagNormalize(dictionary)
	items := []*vo.TagNormalizeItem{
		{Dimension: enum.TagDimensionGenre, Values: []string{"话剧"}},
		{Dimension: enum.TagDimensionVenue, Values: []string{"上海大剧院"}},
	}

	results, err := normalizer.NormalizeTags(context.Background(), items)
	if err != nil {
		t.Fatalf("单维度失败不应让整批报错: %v", err)
	}
	if len(results) != 2 || results[0].Err != "db down" {
		t.Fatalf("genre 组应标记失败: %+v", results)
	}
	if results[1].Err != "" || !reflect.DeepEqual(results[1].Candidates, [][]string{{"上海大剧院"}}) {
		t.Fatalf("venue 组应不受影响: %+v", results[1])
	}
	if dictionary.calls[enum.TagDimensionGenre] != 1 || dictionary.calls[enum.TagDimensionVenue] != 1 {
		t.Fatalf("每个维度应只读一次字典: %+v", dictionary.calls)
	}
}

// TestNormalizeTags_City 断言城市维度可归一
func TestNormalizeTags_City(t *testing.T) {
	dictionary := &tagDictionaryFake{values: map[enum.TagDimension][]string{
		enum.TagDimensionCity: {"上海", "北京"},
	}}
	normalizer := NewTagNormalize(dictionary)
	items := []*vo.TagNormalizeItem{{
		Dimension: enum.TagDimensionCity,
		Values:    []string{"上海市", "北京"},
	}}

	results, err := normalizer.NormalizeTags(context.Background(), items)
	if err != nil {
		t.Fatalf("城市归一失败: %v", err)
	}
	want := []*vo.TagNormalizeItemResult{{
		Dimension:  enum.TagDimensionCity,
		Candidates: [][]string{{"上海"}, {"北京"}},
	}}
	if !reflect.DeepEqual(results, want) {
		t.Fatalf("城市候选不符:\n got  %+v\n want %+v", results, want)
	}
}
