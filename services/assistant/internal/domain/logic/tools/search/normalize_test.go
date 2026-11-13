package search

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// normalizeFakeQuery 以「无结果取值集合」模拟检索，并记录调用次数与入参
type normalizeFakeQuery struct {
	calls   int                // 试查次数
	queries []*vo.ProgramQuery // 每次试查的入参
	empty   map[string]bool    // 标签取值 → 是否返回空结果
	err     error              // 非 nil 时检索直接失败
}

var _ adapter.ProgramQueryClient = (*normalizeFakeQuery)(nil)

// SearchPrograms 按首个 include 标签取值决定是否返回一条命中
func (f *normalizeFakeQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.calls++
	f.queries = append(f.queries, q)
	if f.err != nil {
		return nil, f.err
	}
	if len(q.IncludeTags) > 0 && f.empty[q.IncludeTags[0].Value] {
		return nil, nil
	}
	return []*vo.ProgramHit{{ProgramId: int64(f.calls)}}, nil
}

// ListPrograms 语义归一不消费批量取回
func (f *normalizeFakeQuery) ListPrograms(_ context.Context, _ []int64) ([]*vo.ProgramHit, error) {
	return nil, nil
}

// normalizeTestTag 构造标签条件
func normalizeTestTag(kind enum.TagKind, value string, polarity enum.TagPolarity) vo.TagCondition {
	return vo.TagCondition{
		TagInput: vo.TagInput{Kind: kind, Value: value, Polarity: polarity},
		Source:   enum.TagSourceConversation,
	}
}

// normalizeTestAssertTags 断言标签原样返回
func normalizeTestAssertTags(t *testing.T, got, want []vo.TagCondition) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("标签不应被改写: got %+v, want %+v", got, want)
	}
}

// TestNormalizer_Normalize 覆盖三态结果、试查次数上限与试查失败回退
func TestNormalizer_Normalize(t *testing.T) {
	threeKinds := []vo.TagCondition{
		normalizeTestTag(enum.TagKindGenre, "悬疑", enum.TagPolarityInclude),
		normalizeTestTag(enum.TagKindVenue, "上海大剧院", enum.TagPolarityInclude),
		normalizeTestTag(enum.TagKindArtist, "某剧团", enum.TagPolarityInclude),
	}

	t.Run("全部命中返回 true 且每维度试查一次", func(t *testing.T) {
		fake := &normalizeFakeQuery{}
		tags := append([]vo.TagCondition(nil), threeKinds...)
		got, normalized := NewNormalizer(fake).Normalize(context.Background(), tags, "上海")
		normalizeTestAssertTags(t, got, tags)
		if normalized == nil || !*normalized {
			t.Fatalf("全命中应返回 true: %v", normalized)
		}
		if fake.calls != 3 {
			t.Fatalf("试查次数不符: got %d, want 3", fake.calls)
		}
		for i, query := range fake.queries {
			if query.City != "上海" || query.Page != 1 || query.PageSize != 1 {
				t.Fatalf("第 %d 次试查入参不符: %+v", i, query)
			}
			if len(query.IncludeTags) != 1 || query.IncludeTags[0] != tags[i] {
				t.Fatalf("第 %d 次试查应只带该维度首个标签: %+v", i, query.IncludeTags)
			}
		}
	})

	t.Run("任一未命中返回 false 且保留原词", func(t *testing.T) {
		fake := &normalizeFakeQuery{empty: map[string]bool{"某剧团": true}}
		tags := append([]vo.TagCondition(nil), threeKinds...)
		got, normalized := NewNormalizer(fake).Normalize(context.Background(), tags, "")
		normalizeTestAssertTags(t, got, tags)
		if normalized == nil || *normalized {
			t.Fatalf("存在未命中应返回 false: %v", normalized)
		}
		if got[2].Value != "某剧团" {
			t.Fatalf("未命中应保留原词: %q", got[2].Value)
		}
	})

	t.Run("无 include 标签返回 nil 且不试查", func(t *testing.T) {
		fake := &normalizeFakeQuery{}
		tags := []vo.TagCondition{normalizeTestTag(enum.TagKindGenre, "恐怖", enum.TagPolarityExclude)}
		got, normalized := NewNormalizer(fake).Normalize(context.Background(), tags, "上海")
		normalizeTestAssertTags(t, got, tags)
		if normalized != nil {
			t.Fatalf("未发生归一应返回 nil: %v", normalized)
		}
		if fake.calls != 0 {
			t.Fatalf("不应发起试查: got %d", fake.calls)
		}
	})

	t.Run("空标签返回 nil 且不试查", func(t *testing.T) {
		fake := &normalizeFakeQuery{}
		got, normalized := NewNormalizer(fake).Normalize(context.Background(), nil, "上海")
		if len(got) != 0 || normalized != nil || fake.calls != 0 {
			t.Fatalf("空标签处理不符: tags=%v normalized=%v calls=%d", got, normalized, fake.calls)
		}
	})

	t.Run("试查失败返回 nil 且不影响标签", func(t *testing.T) {
		fake := &normalizeFakeQuery{err: errors.New("downstream unavailable")}
		tags := append([]vo.TagCondition(nil), threeKinds...)
		got, normalized := NewNormalizer(fake).Normalize(context.Background(), tags, "上海")
		normalizeTestAssertTags(t, got, tags)
		if normalized != nil {
			t.Fatalf("试查失败应返回 nil: %v", normalized)
		}
	})

	t.Run("nil 依赖返回 nil 且不试查", func(t *testing.T) {
		tags := append([]vo.TagCondition(nil), threeKinds...)
		got, normalized := NewNormalizer(nil).Normalize(context.Background(), tags, "上海")
		normalizeTestAssertTags(t, got, tags)
		if normalized != nil {
			t.Fatalf("nil 依赖应返回 nil: %v", normalized)
		}
		var empty *Normalizer
		got, normalized = empty.Normalize(context.Background(), tags, "上海")
		normalizeTestAssertTags(t, got, tags)
		if normalized != nil {
			t.Fatalf("nil 接收者应返回 nil: %v", normalized)
		}
	})

	t.Run("试查次数上限为三维度", func(t *testing.T) {
		fake := &normalizeFakeQuery{}
		tags := []vo.TagCondition{
			normalizeTestTag(enum.TagKindGenre, "悬疑", enum.TagPolarityInclude),
			normalizeTestTag(enum.TagKindGenre, "话剧", enum.TagPolarityInclude),
			normalizeTestTag(enum.TagKindVenue, "上海大剧院", enum.TagPolarityInclude),
			normalizeTestTag(enum.TagKindArtist, "某剧团", enum.TagPolarityInclude),
			normalizeTestTag(enum.TagKindArtist, "另一剧团", enum.TagPolarityInclude),
		}
		got, normalized := NewNormalizer(fake).Normalize(context.Background(), tags, "上海")
		normalizeTestAssertTags(t, got, tags)
		if normalized == nil || !*normalized {
			t.Fatalf("全命中应返回 true: %v", normalized)
		}
		if fake.calls != 3 {
			t.Fatalf("试查次数不符: got %d, want 3", fake.calls)
		}
		wantValues := []string{"悬疑", "上海大剧院", "某剧团"}
		for i, want := range wantValues {
			if value := fake.queries[i].IncludeTags[0].Value; value != want {
				t.Fatalf("第 %d 次试查应取该维度首个值: got %q, want %q", i, value, want)
			}
		}
	})
}
