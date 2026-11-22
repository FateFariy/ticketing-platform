package search

import (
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
	City              string            `json:"city,omitempty"`              // 城市原话
	CityMatch         string            `json:"-"`                           // 城市内部匹配值：归一后的目录规范命名，空表示回退 City
	Tags              []vo.TagCondition `json:"tags"`                        // nil 未指定，[] 明确不限
	DateFrom          *time.Time        `json:"dateFrom,omitempty"`          // nil 表示未指定
	DateTo            *time.Time        `json:"dateTo,omitempty"`            // nil 表示未指定
	PriceMax          *common.Decimal   `json:"priceMax,omitempty"`          // 元；nil 表示不限
	ExcludeProgramIds []int64           `json:"excludeProgramIds,omitempty"` // 相似推荐时排除的节目
}

// QueryCity 返回检索与城市圈匹配使用的城市：优先内部匹配值，未解析时回退原话
func (s *SearchSpec) QueryCity() string {
	if s == nil {
		return ""
	}
	if s.CityMatch != "" {
		return s.CityMatch
	}
	return s.City
}

// ToApplied 把领域规格转为边界表示；UpdatedAt 取注入时钟，时间与金额按领域格式输出
func (s *SearchSpec) ToApplied(now time.Time) *vo.AppliedSpec {
	if s == nil {
		return nil
	}
	applied := &vo.AppliedSearchSpec{
		Query: s.Query,
		City:  s.City,
		Tags:  appliedTags(s.Tags),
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
	return &vo.AppliedSpec{Spec: *applied, UpdatedAt: utils.FormatDateTime(now)}
}

// appliedTags 克隆对外投影的标签并清空内部匹配值，仅保留原话；nil 入参仍为 nil
func appliedTags(tags []vo.TagCondition) []vo.TagCondition {
	if tags == nil {
		return nil
	}
	out := make([]vo.TagCondition, len(tags))
	for i, tag := range tags {
		tag.MatchValue = ""
		out[i] = tag
	}
	return out
}

// ToBaseline 返回写入会话基线的规格：剔除来源为记忆的标签，避免记忆补空固化成本轮条件
func (s *SearchSpec) ToBaseline(now time.Time) *vo.AppliedSpec {
	applied := s.ToApplied(now)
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

// allowedCities 未指定城市时返回 nil，表示不限城市；有城市时取内部匹配值
func (s *SearchSpec) allowedCities() []string {
	city := s.QueryCity()
	if city == "" {
		return nil
	}
	return []string{city}
}

// selectTags 按维度与极性筛选标签；艺人的记忆偏好只参与排序，不作为相似推荐阶段条件
func (s *SearchSpec) selectTags(kind enum.TagKind, polarity enum.TagPolarity) []vo.TagCondition {
	return utils.Filter(s.Tags, func(tag vo.TagCondition) bool {
		return tag.Kind == kind && tag.Polarity == polarity &&
			!(kind == enum.TagKindArtist && tag.Source == enum.TagSourceMemory)
	})
}

// similarPhase 以基础条件（城市、时间、预算、排除标签）为底，替换为单维度 include 标签
func (s *SearchSpec) similarPhase(tags []vo.TagCondition) *SearchSpec {
	phase := s.Clone()
	kept := utils.Filter(s.Tags, func(tag vo.TagCondition) bool {
		return tag.Polarity == enum.TagPolarityExclude ||
			(tag.Kind != enum.TagKindArtist && tag.Kind != enum.TagKindGenre)
	})
	phase.Tags = append(kept, tags...)
	return phase
}
