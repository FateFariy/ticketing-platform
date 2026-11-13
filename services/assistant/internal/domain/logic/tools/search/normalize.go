package search

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// normalizeKindLimit 试查次数上限：genre/venue/artist 三个维度各至多一次
const normalizeKindLimit = 3

// Normalizer 语义归一的试查校验：按维度各发一次 pageSize=1 的检索确认取值可命中
type Normalizer struct {
	query adapter.ProgramQueryClient // 节目检索端口，与主检索共用同一 Client
}

// NewNormalizer 构造语义归一校验器
func NewNormalizer(query adapter.ProgramQueryClient) *Normalizer {
	return &Normalizer{query: query}
}

// Normalize 对本轮 include 标签按维度各试查一次；返回校验后的标签与三态归一结果。
// 全部命中为 true，任一未命中为 false 并保留原词，未发生归一或试查失败为 nil
func (n *Normalizer) Normalize(ctx context.Context, tags []vo.TagCondition, city string) ([]vo.TagCondition, *bool) {
	if n == nil || n.query == nil {
		return tags, nil
	}
	probeTags := normalizeFirstTagPerKind(tags)
	if len(probeTags) == 0 {
		return tags, nil
	}
	allHit := true
	for _, tag := range probeTags {
		hits, err := n.query.SearchPrograms(ctx, &vo.ProgramQuery{
			City:        utils.Trim(city),
			IncludeTags: []vo.TagCondition{tag},
			Page:        1,
			PageSize:    1,
		})
		// 试查失败不影响检索，按未发生归一回传
		if err != nil {
			return tags, nil
		}
		if len(hits) == 0 {
			allHit = false
		}
	}
	return tags, &allHit
}

// normalizeFirstTagPerKind 取每个维度首个 include 标签，维度数不超过试查上限
func normalizeFirstTagPerKind(tags []vo.TagCondition) []vo.TagCondition {
	probes := make([]vo.TagCondition, 0, normalizeKindLimit)
	seen := make(map[enum.TagKind]bool, normalizeKindLimit)
	for _, tag := range tags {
		if tag.Polarity != enum.TagPolarityInclude || seen[tag.Kind] {
			continue
		}
		// 艺人的记忆偏好只参与排序，不进入检索试查
		if tag.Kind == enum.TagKindArtist && tag.Source == enum.TagSourceMemory {
			continue
		}
		if len(probes) >= normalizeKindLimit {
			break
		}
		seen[tag.Kind] = true
		probes = append(probes, tag)
	}
	return probes
}
