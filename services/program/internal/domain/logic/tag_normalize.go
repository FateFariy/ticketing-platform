package logic

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

const tagCandidateLimit = 3 // 单次归一最多返回的候选数

// TagNormalizer 标签归一能力
type TagNormalizer interface {
	// NormalizeTags 按维度批量归一多个取值，返回值与入参等长，逐值给出候选
	NormalizeTags(ctx context.Context, dimension enum.TagDimension, values []string) ([][]string, error)
}

// tagCacheEntry 单个维度的目录取值缓存
type tagCacheEntry struct {
	values    []string  // 目录去重取值
	expiresAt time.Time // 过期时间
}

// TagNormalizeImpl 基于目录标签字典的归一实现：按维度缓存取值集合，在内存中完成候选匹配
type TagNormalizeImpl struct {
	dictionary adapter.TagDictionary // 目录标签字典
	ttl        time.Duration         // 取值集合缓存过期时间
	now        func() time.Time      // 时钟，便于测试
	mu         sync.RWMutex          // 保护 cache
	cache      map[enum.TagDimension]*tagCacheEntry
}

var _ TagNormalizer = (*TagNormalizeImpl)(nil)

// NewTagNormalize 构造标签归一实现；now 为 nil 时使用 time.Now
func NewTagNormalize(dictionary adapter.TagDictionary, ttl time.Duration, now func() time.Time) *TagNormalizeImpl {
	if now == nil {
		now = time.Now
	}
	return &TagNormalizeImpl{
		dictionary: dictionary,
		ttl:        ttl,
		now:        now,
		cache:      make(map[enum.TagDimension]*tagCacheEntry, 3),
	}
}

// NormalizeTags 校验维度后读取一次取值集合，逐值匹配；
// 返回值与入参等长，单值无候选为空切片且不影响同批其余项
func (t *TagNormalizeImpl) NormalizeTags(ctx context.Context, dimension enum.TagDimension,
	values []string) ([][]string, error) {
	if !dimension.IsValid() {
		return nil, fmt.Errorf("标签归一不支持的维度: %q", dimension)
	}
	if len(values) == 0 {
		return [][]string{}, nil
	}
	catalog, err := t.tagValues(ctx, dimension)
	if err != nil {
		return nil, err
	}
	candidates := make([][]string, 0, len(values))
	for _, value := range values {
		candidates = append(candidates, matchTagCandidates(value, catalog))
	}
	return candidates, nil
}

// tagValues 读取维度取值集合，命中未过期缓存时不访问存储
func (t *TagNormalizeImpl) tagValues(ctx context.Context, dimension enum.TagDimension) ([]string, error) {
	t.mu.RLock()
	entry := t.cache[dimension]
	if entry != nil && entry.expiresAt.After(t.now()) {
		values := entry.values
		t.mu.RUnlock()
		return values, nil
	}
	t.mu.RUnlock()

	values, err := t.dictionary.ListTagValues(ctx, dimension)
	if err != nil {
		return nil, fmt.Errorf("读取标签字典 %s: %w", dimension, err)
	}
	t.mu.Lock()
	t.cache[dimension] = &tagCacheEntry{values: values, expiresAt: t.now().Add(t.ttl)}
	t.mu.Unlock()
	return values, nil
}

// tagCandidate 候选与请求值的相似度
type tagCandidate struct {
	value string // 目录取值
	exact bool   // 是否与请求值整串相等（忽略大小写）
	delta int    // 与请求值的字符数差
}

// matchTagCandidates 取候选：整串相等优先，双向包含兜底；
// 按「整串优先 → 字符数差升序 → 字典序」排序，去重后截断到 3 条
func matchTagCandidates(request string, values []string) []string {
	request = utils.Trim(request)
	if request == "" {
		return []string{}
	}
	requestLen := utils.Len(request)
	candidates := make([]tagCandidate, 0, len(values))
	for _, raw := range values {
		value := utils.Trim(raw)
		if value == "" {
			continue
		}
		exact := utils.EqualsIgnoreCase(value, request)
		if !exact && !utils.ContainsFold(value, request) && !utils.ContainsFold(request, value) {
			continue
		}
		candidates = append(candidates, tagCandidate{
			value: value,
			exact: exact,
			delta: abs(requestLen - utils.Len(value)),
		})
	}
	slices.SortFunc(candidates, func(a, b tagCandidate) int {
		if a.exact != b.exact {
			if a.exact {
				return -1
			}
			return 1
		}
		if compared := cmp.Compare(a.delta, b.delta); compared != 0 {
			return compared
		}
		return cmp.Compare(a.value, b.value)
	})
	result := utils.Map(candidates, func(candidate tagCandidate) string { return candidate.value })
	result = utils.Distinct(result)
	result = utils.Limit(result, tagCandidateLimit)
	return result
}

// abs 返回整数绝对值
func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
