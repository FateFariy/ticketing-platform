package search

import (
	"context"
	"slices"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// cityNormalizerFake 记录多城归一入参并按取值回填候选
type cityNormalizerFake struct {
	candidates map[string][]string
	requests   [][]*vo.TagNormalizeItem
}

var _ adapter.TagNormalizer = (*cityNormalizerFake)(nil)

func (f *cityNormalizerFake) NormalizeTags(_ context.Context, items []*vo.TagNormalizeItem) ([]*vo.TagNormalizeItemResult, error) {
	f.requests = append(f.requests, items)
	results := make([]*vo.TagNormalizeItemResult, len(items))
	for i, item := range items {
		result := &vo.TagNormalizeItemResult{Kind: item.Kind, Candidates: make([][]string, len(item.Values))}
		for j, value := range item.Values {
			result.Candidates[j] = f.candidates[value]
		}
		results[i] = result
	}
	return results, nil
}

// TestSearchSpec_QueryCities 覆盖多城取值的逐位优先与回退
func TestSearchSpec_QueryCities(t *testing.T) {
	tests := []struct {
		name string
		spec *SearchSpec
		want []string
	}{
		{"规范值全部命中", &SearchSpec{City: []string{"上海市", "北京市"}, CityMatch: []string{"上海", "北京"}}, []string{"上海", "北京"}},
		{"部分城市无规范值", &SearchSpec{City: []string{"上海市", "北京市"}, CityMatch: []string{"上海"}}, []string{"上海", "北京市"}},
		{"无规范值回退原话", &SearchSpec{City: []string{"上海市"}}, []string{"上海市"}},
		{"未指定城市", &SearchSpec{}, nil},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.spec.QueryCities(); !slices.Equal(got, testCase.want) {
				t.Fatalf("检索城市不符: got %v want %v", got, testCase.want)
			}
		})
	}
}

// TestSpecAssembler_MultipleCitiesNormalization 验证多城归一逐位对应、无候选保留原值且工作记忆保留原话数组
func TestSpecAssembler_MultipleCitiesNormalization(t *testing.T) {
	normalizer := &cityNormalizerFake{candidates: map[string][]string{
		"上海市": {"上海"},
		"北京市": {"北京"},
	}}
	raw := []string{"上海市", "北京市", "未知市"}
	result, err := NewSpecAssembler(nil, normalizer).Build(context.Background(), &SearchInput{City: raw}, relaxTestNow)
	if err != nil {
		t.Fatalf("合成规格失败: %v", err)
	}
	wantQuery := []string{"上海", "北京", "未知市"}
	if !slices.Equal(result.Spec.City, raw) || !slices.Equal(result.Spec.CityMatch, wantQuery) {
		t.Fatalf("多城归一或原话保留不符: city=%v cityMatch=%v", result.Spec.City, result.Spec.CityMatch)
	}
	if got := result.Spec.QueryCities(); !slices.Equal(got, wantQuery) {
		t.Fatalf("检索城市不符: got %v want %v", got, wantQuery)
	}
	if len(normalizer.requests) != 1 || len(normalizer.requests[0]) != 1 {
		t.Fatalf("多城应并入同一次归一请求: %+v", normalizer.requests)
	}
	item := normalizer.requests[0][0]
	if item.Kind != enum.TagKindCity || !slices.Equal(item.Values, raw) {
		t.Fatalf("城市归一入参不符: %+v", item)
	}
	memory := result.Spec.ToWorkingMemory(relaxTestNow)
	if !slices.Equal(memory.Spec.City, raw) {
		t.Fatalf("工作记忆应保留原话数组: got %v want %v", memory.Spec.City, raw)
	}
}
