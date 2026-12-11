package logic

import (
	"cmp"
	"context"
	"fmt"
	"slices"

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

// TagNormalizeImpl 基于目录标签字典的归一实现：读取取值集合后在内存中完成候选匹配
type TagNormalizeImpl struct {
	dictionary adapter.TagDictionary // 目录标签字典
}

var _ TagNormalizer = (*TagNormalizeImpl)(nil)

// NewTagNormalize 构造标签归一实现
func NewTagNormalize(dictionary adapter.TagDictionary) *TagNormalizeImpl {
	return &TagNormalizeImpl{dictionary: dictionary}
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
	catalog, err := t.dictionary.ListTagValues(ctx, dimension)
	if err != nil {
		return nil, fmt.Errorf("读取标签字典 %s: %w", dimension, err)
	}
	candidates := make([][]string, 0, len(values))
	for _, value := range values {
		candidates = append(candidates, matchTagCandidates(value, catalog))
	}
	return candidates, nil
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
			delta: utils.Abs(requestLen - utils.Len(value)),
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
