package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// BuildSpec 按「本轮显式 > baseline > memoryTags 补空」合成检索规格。
// 不修改入参 baseline 与 memoryTags；时间无法解析时丢弃该窗口并记入 dropped，金额非法返回 common.ErrInvalidParam
func BuildSpec(in *vo.SearchInput, baseline *vo.SearchSpec, memoryTags []vo.TagCondition, now time.Time) (*vo.SearchSpec, []enum.Slot, error) {
	var dropped []enum.Slot
	spec := &vo.SearchSpec{}
	if baseline != nil {
		spec.Query = baseline.Query
		spec.City = baseline.City
		spec.DateFrom = utils.ClonePointer(baseline.DateFrom)
		spec.DateTo = utils.ClonePointer(baseline.DateTo)
		spec.PriceMax = utils.ClonePointer(baseline.PriceMax)
	}
	var inTags []vo.TagInput
	if in != nil {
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
				return nil, nil, fmt.Errorf("解析单张预算 %q: %w", in.PriceMax, common.ErrInvalidParam)
			}
			spec.PriceMax = &price
		}
		// 排除节目只对当轮相似推荐生效，不进入基线
		if len(in.ExcludeProgramIds) > 0 {
			spec.ExcludeProgramIds = append([]int64(nil), in.ExcludeProgramIds...)
		}
		inTags = in.Tags
	}
	spec.Tags = mergeSpecTags(baseline, inTags, memoryTags)
	return spec, dropped, nil
}

// mergeSpecTags 合并标签：基线只保留 include，本轮覆盖同 (kind,value) 项，记忆补空 genre/venue 正向槽位
func mergeSpecTags(baseline *vo.SearchSpec, inTags []vo.TagInput, memoryTags []vo.TagCondition) []vo.TagCondition {
	var merged []vo.TagCondition
	positions := make(map[string]int)
	if baseline != nil {
		for _, tag := range baseline.Tags {
			if tag.Polarity != enum.TagPolarityInclude {
				continue
			}
			positions[specTagKey(tag.Kind, tag.Value)] = len(merged)
			merged = append(merged, tag)
		}
	}
	for _, tag := range inTags {
		condition := vo.TagCondition{
			TagInput: vo.TagInput{Kind: tag.Kind, Value: utils.Trim(tag.Value), Polarity: tag.Polarity},
			Source:   enum.TagSourceConversation,
		}
		key := specTagKey(condition.Kind, condition.Value)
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
		key := specTagKey(tag.Kind, value)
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
		key := specTagKey(tag.Kind, value)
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
	for _, tag := range tags {
		if tag.Kind == kind && tag.Polarity == enum.TagPolarityInclude {
			return true
		}
	}
	return false
}

// specTagKey 生成标签去重键：维度 + 忽略大小写并去空白的取值
func specTagKey(kind enum.TagKind, value string) string {
	return string(kind) + "\x00" + strings.ToLower(utils.Trim(value))
}
