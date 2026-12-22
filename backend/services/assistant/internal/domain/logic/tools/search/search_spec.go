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
	Query             string             `json:"query,omitempty"`             // 自由文本检索词
	City              []string           `json:"city,omitempty"`              // 城市原话，可多个，任一命中即可
	CityMatch         []string           `json:"-"`                           // 城市内部匹配值，与 City 逐位对应；归一失败时保留原值
	Tags              []*vo.TagCondition `json:"tags"`                        // nil 未指定，[] 明确不限
	DateFrom          *time.Time         `json:"dateFrom,omitempty"`          // nil 表示未指定
	DateTo            *time.Time         `json:"dateTo,omitempty"`            // nil 表示未指定
	PriceMax          *common.Decimal    `json:"priceMax,omitempty"`          // 元；nil 表示不限
	ExcludeProgramIds []int64            `json:"excludeProgramIds,omitempty"` // 相似推荐时排除的节目
	UnrestrictedKinds []enum.TagKind     `json:"unrestrictedKinds,omitempty"` // 本轮显式不限的标签维度
}

// QueryCities 返回逐位优先内部匹配值、缺失位回退原话的检索城市集合
func (s *SearchSpec) QueryCities() []string {
	if s == nil || len(s.City) == 0 {
		return nil
	}
	cities := make([]string, len(s.City))
	for i, city := range s.City {
		cities[i] = city
		if i < len(s.CityMatch) && s.CityMatch[i] != "" {
			cities[i] = s.CityMatch[i]
		}
	}
	return cities
}

// ToWorkingMemory 事件侧投影：本轮生效条件的边界表示，保留原话、记忆来源与排除标签；
// UpdatedAt 取注入时钟，时间与金额按领域格式输出
func (s *SearchSpec) ToWorkingMemory(now time.Time) *vo.WorkingMemory {
	if s == nil {
		return nil
	}
	memory := &vo.WorkingMemorySpec{
		Query:             s.Query,
		City:              slices.Clone(s.City),
		Tags:              utils.ClonePointers(s.Tags),
		UnrestrictedKinds: slices.Clone(s.UnrestrictedKinds),
	}
	if s.DateFrom != nil {
		memory.DateFrom = utils.FormatDateTime(*s.DateFrom)
	}
	if s.DateTo != nil {
		memory.DateTo = utils.FormatDateTime(*s.DateTo)
	}
	if s.PriceMax != nil {
		memory.PriceMax = s.PriceMax.String()
	}
	return &vo.WorkingMemory{
		Spec:               *memory,
		SearchedProgramIds: []int64{},
		UpdatedAt:          utils.FormatDateTime(now),
	}
}

// Clone 复制规格，避免放宽与排除改写调用方数据
func (s *SearchSpec) Clone() *SearchSpec {
	if s == nil {
		return nil
	}
	clone := *s
	clone.City = slices.Clone(s.City)
	clone.CityMatch = slices.Clone(s.CityMatch)
	clone.Tags = utils.ClonePointers(s.Tags)
	clone.ExcludeProgramIds = slices.Clone(s.ExcludeProgramIds)
	clone.DateFrom = utils.ClonePointer(s.DateFrom)
	clone.DateTo = utils.ClonePointer(s.DateTo)
	clone.PriceMax = utils.ClonePointer(s.PriceMax)
	clone.UnrestrictedKinds = slices.Clone(s.UnrestrictedKinds)
	return &clone
}

// selectTags 按维度与极性筛选标签；艺人的记忆偏好只参与排序，不作为相似推荐阶段条件
func (s *SearchSpec) selectTags(kind enum.TagKind, polarity enum.TagPolarity) []*vo.TagCondition {
	return utils.Filter(s.Tags, func(tag *vo.TagCondition) bool {
		return tag.Kind == kind && tag.Polarity == polarity &&
			!(kind == enum.TagKindArtist && tag.Source == enum.TagSourceMemory)
	})
}

// similarPhase 以基础条件（城市、时间、预算、排除标签）为底，替换为单维度 include 标签
func (s *SearchSpec) similarPhase(tags []*vo.TagCondition) *SearchSpec {
	phase := s.Clone()
	kept := utils.Filter(s.Tags, func(tag *vo.TagCondition) bool {
		return tag.Polarity == enum.TagPolarityExclude ||
			(tag.Kind != enum.TagKindArtist && tag.Kind != enum.TagKindGenre)
	})
	phase.Tags = append(kept, tags...)
	return phase
}
