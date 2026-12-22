package search

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// SpecBuildResult 单轮规格装配结果：生效规格与本轮被丢弃的约束槽位
type SpecBuildResult struct {
	Spec    *SearchSpec // 本轮生效规格
	Dropped []enum.Slot // 本轮被丢弃的约束槽位
}

// SpecAssembler 检索规格装配器：持有记忆读取与标签归一端口，每轮只按本轮入参装配
type SpecAssembler struct {
	memory     memory.PreferenceReader // 记忆偏好读取端口，nil 表示不做记忆补空
	normalizer adapter.TagNormalizer   // 标签与城市归一端口，nil 表示不解析
}

// NewSpecAssembler 构造检索规格装配器；端口为 nil 表示对应能力关闭
func NewSpecAssembler(reader memory.PreferenceReader, normalizer adapter.TagNormalizer) *SpecAssembler {
	return &SpecAssembler{memory: reader, normalizer: normalizer}
}

// Build 只按本轮入参装配检索规格：显式条件优先，省略字段即清除，服务端不读取或合并历史条件。
// 合并前把本轮标签按维度批量解析为目录规范值，只写入内部匹配值；城市同样解析；
// 解析报错或零候选保留原值，不阻断检索。记忆标签写入时已归一，不重复解析。
// 时间无法解析时丢弃该窗口并记入 Dropped，金额非法返回 common.ErrInvalidParam
func (a *SpecAssembler) Build(ctx context.Context, in *SearchInput, now time.Time) (*SpecBuildResult, error) {
	var memoryTags []*vo.TagCondition
	if a.memory != nil {
		memoryTags = a.memory.Tags(ctx, in.UserId)
	}

	var dropped []enum.Slot
	spec := &SearchSpec{
		Query: in.Query,
		City:  in.City,
	}
	// 本轮给出任一时间边界即整段使用本轮解析结果
	if in.DateFrom != "" || in.DateTo != "" {
		from, to, err := parseTimeWindow(in.DateFrom, in.DateTo, now)
		spec.DateFrom, spec.DateTo = from, to
		if err != nil {
			dropped = append(dropped, enum.SlotTimePref)
		}
	}
	if in.PriceMax != "" {
		price, err := common.NewFromString(in.PriceMax)
		if err != nil || price.IsNegative() {
			return nil, fmt.Errorf("解析单张预算 %q: %w", in.PriceMax, common.ErrInvalidParam)
		}
		spec.PriceMax = &price
	}
	// 排除节目只对当轮相似推荐生效，不进入工作记忆条件
	spec.ExcludeProgramIds = slices.Clone(in.ExcludeProgramIds)
	matches, cityMatches := a.normalizeMatches(ctx, in.Tags, spec.City)
	spec.UnrestrictedKinds = effectiveUnrestrictedKinds(in.UnrestrictedKinds, in.Tags)
	spec.Tags = mergeSpecTags(in.Tags, memoryTags, matches, spec.UnrestrictedKinds)
	spec.CityMatch = cityMatches
	return &SpecBuildResult{Spec: spec, Dropped: dropped}, nil
}

// effectiveUnrestrictedKinds 返回实际生效的不限维度：本轮已给出该维度显式标签时以显式标签为准，忽略不限标记
func effectiveUnrestrictedKinds(declared []enum.TagKind, inTags []*vo.TagFilter) []enum.TagKind {
	explicit := utils.MapBy(inTags, func(tag *vo.TagFilter) (enum.TagKind, bool) { return tag.Kind, true })
	return utils.Filter(declared, func(kind enum.TagKind) bool { return !explicit[kind] })
}

// normalizeMatches 一次请求归一本轮标签与城市，返回「维度 + 原话」到规范值的映射及逐位对应的城市规范值；
// 某组失败只跳过该组；城市零候选或无规范值时保留原值，由调用方回退原话
func (a *SpecAssembler) normalizeMatches(ctx context.Context, inTags []*vo.TagFilter, cities []string) (map[string]string, []string) {
	if a.normalizer == nil {
		return nil, nil
	}
	valuesByKind := make(map[enum.TagKind][]string, 3)
	seen := make(map[string]bool)
	collect := func(kind enum.TagKind, value string) {
		if !kind.IsNormalizable() || value == "" {
			return
		}
		key := tagValueKey(kind, value)
		if seen[key] {
			return
		}
		seen[key] = true
		valuesByKind[kind] = append(valuesByKind[kind], value)
	}
	for _, tag := range inTags {
		collect(tag.Kind, tag.Value)
	}
	items := make([]*vo.TagNormalizeItem, 0, 4)
	// 固定维度顺序保证批量调用可预期，城市作为最后一组
	for _, kind := range []enum.TagKind{enum.TagKindGenre, enum.TagKindVenue, enum.TagKindArtist} {
		if values := valuesByKind[kind]; len(values) > 0 {
			items = append(items, &vo.TagNormalizeItem{Kind: kind, Values: values})
		}
	}
	if len(cities) > 0 {
		items = append(items, &vo.TagNormalizeItem{Kind: enum.TagKindCity, Values: cities})
	}
	if len(items) == 0 {
		return map[string]string{}, nil
	}
	results, err := a.normalizer.NormalizeTags(ctx, items)
	if err != nil {
		logx.Errorf("assistant 检索归一失败，按原值继续: items=%d results=%d err=%v", len(items), len(results), err)
		return map[string]string{}, nil
	}
	matches := make(map[string]string)
	var cityMatches []string
	for i, result := range results {
		if result.Err != "" {
			logx.Errorf("assistant 检索归一失败 kind=%s: %s", result.Kind, result.Err)
			continue
		}
		if result.Kind == enum.TagKindCity {
			cityMatches = make([]string, 0, len(items[i].Values))
			for j, value := range items[i].Values {
				if len(result.Candidates[j]) > 0 {
					cityMatches = append(cityMatches, result.Candidates[j][0])
				} else {
					cityMatches = append(cityMatches, value)
				}
			}
			continue
		}
		for j, value := range items[i].Values {
			if len(result.Candidates[j]) > 0 {
				matches[tagValueKey(result.Kind, value)] = result.Candidates[j][0]
			}
		}
	}
	return matches, cityMatches
}

// tagValueKey 生成归一映射的查找键：维度 + 忽略大小写的原话
func tagValueKey(kind enum.TagKind, value string) string {
	return vo.TagFilter{Kind: kind, Value: value}.Key()
}

// mergeSpecTags 以维度 + 规范值合并标签：本轮显式条件覆盖记忆同值条件；记忆正向偏好只补类型/场馆空位、
// 艺人正向偏好只供排序，记忆负向偏好只作本地过滤；声明不限的维度不参与该维度的记忆投影。
// matches 为本轮原话到规范值的映射，只写入 MatchValue，不改变原话。
func mergeSpecTags(inTags []*vo.TagFilter, memoryTags []*vo.TagCondition,
	matches map[string]string, unrestricted []enum.TagKind) []*vo.TagCondition {
	var merged []*vo.TagCondition
	positions := make(map[string]int)
	for _, tag := range inTags {
		condition := &vo.TagCondition{
			TagFilter:  vo.TagFilter{Kind: tag.Kind, Value: tag.Value, Polarity: tag.Polarity},
			Source:     enum.TagSourceConversation,
			MatchValue: matches[tagValueKey(tag.Kind, tag.Value)],
		}
		key := condition.Key()
		if at, ok := positions[key]; ok {
			merged[at] = condition
			continue
		}
		positions[key] = len(merged)
		merged = append(merged, condition)
	}

	unrestrictedKinds := utils.MapBy(unrestricted, func(kind enum.TagKind) (enum.TagKind, bool) { return kind, true })
	appendMemory := func(tag *vo.TagCondition) {
		if unrestrictedKinds[tag.Kind] {
			return
		}
		key := tag.Key()
		if _, ok := positions[key]; ok {
			return
		}
		positions[key] = len(merged)
		merged = append(merged, utils.ClonePointer(tag))
	}

	// 记忆 genre/venue 正向偏好只补本轮未给出 include 的空位
	for _, tag := range memoryTags {
		if tag.Polarity != enum.TagPolarityInclude ||
			(tag.Kind != enum.TagKindGenre && tag.Kind != enum.TagKindVenue) {
			continue
		}
		if specHasIncludeKind(merged, tag.Kind) {
			continue
		}
		appendMemory(tag)
	}
	// 艺人正向偏好只参与排序：保留在规格中供排序消费，但不进入检索下推
	for _, tag := range memoryTags {
		if tag.Polarity == enum.TagPolarityInclude && tag.Kind == enum.TagKindArtist {
			appendMemory(tag)
		}
	}
	// 记忆负向偏好只作本地过滤，同规范值与本轮显式条件冲突时以本轮为准
	for _, tag := range memoryTags {
		if tag.Polarity == enum.TagPolarityExclude {
			appendMemory(tag)
		}
	}
	return merged
}

// specHasIncludeKind 判断标签列表中是否已有该维度的包含型标签
func specHasIncludeKind(tags []*vo.TagCondition, kind enum.TagKind) bool {
	return slices.ContainsFunc(tags, func(tag *vo.TagCondition) bool {
		return tag.Kind == kind && tag.Polarity == enum.TagPolarityInclude
	})
}
