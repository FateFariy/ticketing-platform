package search

import (
	"fmt"
	"slices"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// SearchSpec 检索规格：工具内部使用的强类型条件，时间与金额为领域类型
type SearchSpec struct {
	Query             string            `json:"query,omitempty"`             // 自由文本检索词
	City              string            `json:"city,omitempty"`              // 城市
	Tags              []vo.TagCondition `json:"tags"`                        // nil 未指定，[] 明确不限
	DateFrom          *time.Time        `json:"dateFrom,omitempty"`          // nil 表示未指定
	DateTo            *time.Time        `json:"dateTo,omitempty"`            // nil 表示未指定
	PriceMax          *common.Decimal   `json:"priceMax,omitempty"`          // 元；nil 表示不限
	ExcludeProgramIds []int64           `json:"excludeProgramIds,omitempty"` // 相似推荐时排除的节目
}

// ToApplied 把领域规格转为边界表示；时间按 UTC+8 的 YYYY-MM-DD HH:mm:ss 输出，金额按十进制字符串输出
func (s *SearchSpec) ToApplied() *vo.AppliedSpec {
	if s == nil {
		return nil
	}
	applied := &vo.AppliedSearchSpec{
		Query: s.Query,
		City:  s.City,
		Tags:  s.Tags,
	}
	if s.DateFrom != nil {
		applied.DateFrom = utils.FormatDateTime(*s.DateFrom)
	}
	if s.DateTo != nil {
		applied.DateTo = utils.FormatDateTime(*s.DateTo)
	}
	if s.PriceMax != nil {
		applied.PriceMax = s.PriceMax.String()
	}
	return &vo.AppliedSpec{Spec: *applied, UpdatedAt: utils.FormatDateTime(time.Now())}
}

// ToBaseline 返回写入会话基线的规格：剔除来源为记忆的标签，避免记忆补空固化成本轮条件
func (s *SearchSpec) ToBaseline() *vo.AppliedSpec {
	applied := s.ToApplied()
	tags := make([]vo.TagCondition, 0, len(applied.Spec.Tags))
	for _, tag := range applied.Spec.Tags {
		if tag.Source == enum.TagSourceMemory {
			continue
		}
		tags = append(tags, tag)
	}
	applied.Spec.Tags = tags
	return applied
}

// Clone 复制规格，避免放宽与排除改写调用方数据
func (s *SearchSpec) Clone() *SearchSpec {
	if s == nil {
		return nil
	}
	clone := *s
	clone.Tags = slices.Clone(s.Tags)
	clone.ExcludeProgramIds = slices.Clone(s.ExcludeProgramIds)
	clone.DateFrom = utils.ClonePointer(s.DateFrom)
	clone.DateTo = utils.ClonePointer(s.DateTo)
	clone.PriceMax = utils.ClonePointer(s.PriceMax)
	return &clone
}

// FromApplied 把边界表示还原为领域规格；接收者为 nil 或时间、金额解析失败时对应字段留空
func FromApplied(a *vo.AppliedSpec) *SearchSpec {
	if a == nil {
		return nil
	}
	spec := &SearchSpec{
		Query: a.Spec.Query,
		City:  a.Spec.City,
		Tags:  a.Spec.Tags,
	}
	if from, err := utils.ParseDateTime(a.Spec.DateFrom); err == nil {
		spec.DateFrom = &from
	}
	if to, err := utils.ParseDateTime(a.Spec.DateTo); err == nil {
		spec.DateTo = &to
	}
	if a.Spec.PriceMax != "" {
		if price, err := common.NewFromString(a.Spec.PriceMax); err == nil {
			spec.PriceMax = &price
		}
	}
	return spec
}

// BuildSpec 按「本轮显式 > baseline > memoryTags 补空」合成检索规格。
// 不修改入参 baseline 与 memoryTags；时间无法解析时丢弃该窗口并记入 dropped，金额非法返回 common.ErrInvalidParam
func BuildSpec(in *SearchInput, baseline *SearchSpec, memoryTags []vo.TagCondition, now time.Time) (*SearchSpec, []enum.Slot, error) {
	var dropped []enum.Slot
	spec := &SearchSpec{}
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
func mergeSpecTags(baseline *SearchSpec, inTags []vo.TagInput, memoryTags []vo.TagCondition) []vo.TagCondition {
	var merged []vo.TagCondition
	positions := make(map[string]int)
	if baseline != nil {
		for _, tag := range baseline.Tags {
			if tag.Polarity != enum.TagPolarityInclude {
				continue
			}
			positions[tag.Key()] = len(merged)
			merged = append(merged, tag)
		}
	}
	for _, tag := range inTags {
		condition := vo.TagCondition{
			TagInput: vo.TagInput{Kind: tag.Kind, Value: utils.Trim(tag.Value), Polarity: tag.Polarity},
			Source:   enum.TagSourceConversation,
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
	for _, tag := range tags {
		if tag.Kind == kind && tag.Polarity == enum.TagPolarityInclude {
			return true
		}
	}
	return false
}
