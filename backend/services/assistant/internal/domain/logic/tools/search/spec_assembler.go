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

// SpecAssembler 检索规格装配器：长期持有基线存储、记忆读取与标签归一端口，每轮数据经方法参数传入
type SpecAssembler struct {
	baselines  adapter.AppliedSpecStore // 生效规格会话缓存，nil 表示不读写基线
	memory     memory.PreferenceReader  // 记忆偏好读取端口，nil 表示不做记忆补空
	normalizer adapter.TagNormalizer    // 标签与城市归一端口，nil 表示不解析
}

// NewSpecAssembler 构造检索规格装配器；端口为 nil 表示对应能力关闭
func NewSpecAssembler(baselines adapter.AppliedSpecStore, reader memory.PreferenceReader,
	normalizer adapter.TagNormalizer) *SpecAssembler {
	return &SpecAssembler{
		baselines:  baselines,
		memory:     reader,
		normalizer: normalizer,
	}
}

// Build 按「本轮显式 > 基线 > 记忆补空」装配本轮检索规格。
// 合并前把本轮标签与基线包含型标签按维度批量解析为目录规范值，只写入内部匹配值；城市同样解析；
// 解析报错或零候选保留原值，不阻断检索。记忆标签不重复解析。
// 时间无法解析时丢弃该窗口并记入 Dropped，金额非法返回 common.ErrInvalidParam
func (a *SpecAssembler) Build(ctx context.Context, in *SearchInput, now time.Time) (*SpecBuildResult, error) {
	baseline := &SearchSpec{}
	if a.baselines != nil {
		if loaded := FromApplied(a.baselines.Load(ctx, in.ConversationId)); loaded != nil {
			baseline = loaded
		}
	}
	var memoryTags []vo.TagCondition
	if a.memory != nil {
		memoryTags = a.memory.Tags(ctx, in.UserId)
	}

	var dropped []enum.Slot
	spec := &SearchSpec{
		Query:    baseline.Query,
		City:     baseline.City,
		DateFrom: utils.ClonePointer(baseline.DateFrom),
		DateTo:   utils.ClonePointer(baseline.DateTo),
		PriceMax: utils.ClonePointer(baseline.PriceMax),
	}

	if query := utils.Trim(in.Query); query != "" {
		spec.Query = query
	}
	if city := utils.Trim(in.City); city != "" {
		spec.City = city
	}
	// 本轮给出任一时间边界即整段使用本轮解析结果，不与基线混拼
	if !utils.IsBlank(in.DateFrom) || !utils.IsBlank(in.DateTo) {
		from, to, err := parseTimeWindow(in.DateFrom, in.DateTo, now)
		spec.DateFrom, spec.DateTo = from, to
		if err != nil {
			dropped = append(dropped, enum.SlotTimePref)
		}
	}
	if !utils.IsBlank(in.PriceMax) {
		price, err := common.NewFromString(utils.Trim(in.PriceMax))
		if err != nil || price.IsNegative() {
			return nil, fmt.Errorf("解析单张预算 %q: %w", in.PriceMax, common.ErrInvalidParam)
		}
		spec.PriceMax = &price
	}
	// 排除节目只对当轮相似推荐生效，不进入基线
	spec.ExcludeProgramIds = slices.Clone(in.ExcludeProgramIds)
	matches, cityMatch := a.normalizeMatches(ctx, baseline, in.Tags, spec.City)
	spec.Tags = mergeSpecTags(baseline, in.Tags, memoryTags, matches)
	spec.CityMatch = cityMatch
	return &SpecBuildResult{Spec: spec, Dropped: dropped}, nil
}

// Save 把本轮生效规格写回会话基线；基线存储缺失时不做任何事
func (a *SpecAssembler) Save(ctx context.Context, conversationId string, spec *SearchSpec, now time.Time) {
	if a.baselines == nil {
		return
	}
	a.baselines.Save(ctx, conversationId, spec.ToBaseline(now))
}

// normalizeMatches 一次请求归一标签与城市，返回「维度 + 原话」到规范值的映射及城市规范值；
// 某组失败只跳过该组，零候选不产生映射，由调用方回退原值
func (a *SpecAssembler) normalizeMatches(ctx context.Context, baseline *SearchSpec,
	inTags []vo.TagInput, city string) (map[string]string, string) {
	if a.normalizer == nil {
		return nil, ""
	}
	valuesByKind := make(map[enum.TagKind][]string, 3)
	seen := make(map[string]bool)
	collect := func(kind enum.TagKind, value string) {
		if !kind.IsNormalizable() {
			return
		}
		value = utils.Trim(value)
		if value == "" {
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
	for _, tag := range baseline.Tags {
		if tag.Polarity == enum.TagPolarityInclude {
			collect(tag.Kind, tag.Value)
		}
	}
	items := make([]*vo.TagNormalizeItem, 0, 4)
	// 固定维度顺序保证批量调用可预期，城市作为最后一组
	for _, kind := range []enum.TagKind{enum.TagKindGenre, enum.TagKindVenue, enum.TagKindArtist} {
		if values := valuesByKind[kind]; len(values) > 0 {
			items = append(items, &vo.TagNormalizeItem{Kind: kind, Values: values})
		}
	}
	if city = utils.Trim(city); city != "" {
		items = append(items, &vo.TagNormalizeItem{Kind: enum.TagKindCity, Values: []string{city}})
	}
	if len(items) == 0 {
		return map[string]string{}, ""
	}
	results, err := a.normalizer.NormalizeTags(ctx, items)
	if err != nil {
		logx.Errorf("assistant 检索归一失败，按原值继续: items=%d results=%d err=%v", len(items), len(results), err)
		return map[string]string{}, ""
	}
	matches := make(map[string]string)
	cityMatch := ""
	for i, result := range results {
		if result.Err != "" {
			logx.Errorf("assistant 检索归一失败 kind=%s: %s", result.Kind, result.Err)
			continue
		}
		if result.Kind == enum.TagKindCity {
			if len(result.Candidates[0]) > 0 {
				cityMatch = result.Candidates[0][0]
			}
			continue
		}
		for j, value := range items[i].Values {
			if len(result.Candidates[j]) > 0 {
				matches[tagValueKey(result.Kind, value)] = result.Candidates[j][0]
			}
		}
	}
	return matches, cityMatch
}

// tagValueKey 生成归一映射的查找键：维度 + 忽略大小写与空白的原话
func tagValueKey(kind enum.TagKind, value string) string {
	return vo.TagInput{Kind: kind, Value: value}.Key()
}

// mergeSpecTags 合并标签：基线只保留 include，本轮覆盖同 (kind,匹配值) 项，记忆补空 genre/venue 正向槽位；
// matches 为本轮与基线原话到规范值的映射，只写入 MatchValue，不改变原话
func mergeSpecTags(baseline *SearchSpec, inTags []vo.TagInput, memoryTags []vo.TagCondition,
	matches map[string]string) []vo.TagCondition {
	var merged []vo.TagCondition
	positions := make(map[string]int)
	for _, tag := range baseline.Tags {
		if tag.Polarity != enum.TagPolarityInclude {
			continue
		}
		tag.MatchValue = matches[tagValueKey(tag.Kind, tag.Value)]
		positions[tag.Key()] = len(merged)
		merged = append(merged, tag)
	}

	for _, tag := range inTags {
		value := utils.Trim(tag.Value)
		condition := vo.TagCondition{
			TagInput:   vo.TagInput{Kind: tag.Kind, Value: value, Polarity: tag.Polarity},
			Source:     enum.TagSourceConversation,
			MatchValue: matches[tagValueKey(tag.Kind, value)],
		}
		key := condition.Key()
		if at, ok := positions[key]; ok {
			merged[at] = condition
			continue
		}
		positions[key] = len(merged)
		merged = append(merged, condition)
	}
	// 记忆只补 genre/venue 正向槽位，且该维度尚无 include 标签时才补
	for _, tag := range memoryTags {
		if tag.Polarity != enum.TagPolarityInclude {
			continue
		}
		if tag.Kind != enum.TagKindGenre && tag.Kind != enum.TagKindVenue {
			continue
		}
		value := utils.Trim(tag.Value)
		if value == "" || specHasIncludeKind(merged, tag.Kind) {
			continue
		}
		merged = append(merged, vo.TagCondition{
			TagInput: vo.TagInput{Kind: tag.Kind, Value: value, Polarity: enum.TagPolarityInclude},
			Source:   enum.TagSourceMemory,
		})
	}
	// 艺人正向偏好只参与排序：保留在规格中供排序消费，但不进入检索下推；同 (kind,value) 已给出时不重复补
	for _, tag := range memoryTags {
		if tag.Polarity != enum.TagPolarityInclude || tag.Kind != enum.TagKindArtist {
			continue
		}
		value := utils.Trim(tag.Value)
		if value == "" {
			continue
		}
		key := tag.Key()
		if _, ok := positions[key]; ok {
			continue
		}
		positions[key] = len(merged)
		merged = append(merged, vo.TagCondition{
			TagInput: vo.TagInput{Kind: tag.Kind, Value: value, Polarity: enum.TagPolarityInclude},
			Source:   enum.TagSourceMemory,
		})
	}
	// 记忆负向槽位一律投影为 exclude，由本地过滤剔除；同 (kind,value) 已被本轮或基线给出时不重复补
	for _, tag := range memoryTags {
		if tag.Polarity != enum.TagPolarityExclude {
			continue
		}
		value := utils.Trim(tag.Value)
		if value == "" {
			continue
		}
		key := tag.Key()
		if _, ok := positions[key]; ok {
			continue
		}
		positions[key] = len(merged)
		merged = append(merged, vo.TagCondition{
			TagInput: vo.TagInput{Kind: tag.Kind, Value: value, Polarity: enum.TagPolarityExclude},
			Source:   enum.TagSourceMemory,
		})
	}
	return merged
}

// specHasIncludeKind 判断标签列表中是否已有该维度的包含型标签
func specHasIncludeKind(tags []vo.TagCondition, kind enum.TagKind) bool {
	return slices.ContainsFunc(tags, func(tag vo.TagCondition) bool {
		return tag.Kind == kind && tag.Polarity == enum.TagPolarityInclude
	})
}
