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
	Cities            []string           `json:"cities,omitempty"`            // 城市规范值（归一后），可多个，任一命中即可；归一失败位保留用户原值
	Tags              []*vo.TagCondition `json:"tags"`                        // nil 未指定，[] 明确不限
	DateFrom          *time.Time         `json:"dateFrom,omitempty"`          // nil 表示未指定
	DateTo            *time.Time         `json:"dateTo,omitempty"`            // nil 表示未指定
	PriceMax          *common.Decimal    `json:"priceMax,omitempty"`          // 元；nil 表示不限
	ExcludeProgramIds []int64            `json:"excludeProgramIds,omitempty"` // 本轮排除的节目，仅作排除、不切换检索模式
	UnrestrictedKinds []enum.TagKind     `json:"unrestrictedKinds,omitempty"` // 本轮显式不限的标签维度
}

// ToWorkingMemory 事件侧投影：本轮生效条件的边界表示，城市以归一后的规范值下发；
// UpdatedAt 取注入时钟，时间与金额按领域格式输出
func (s *SearchSpec) ToWorkingMemory(now time.Time) *vo.WorkingMemory {
	if s == nil {
		return nil
	}
	memory := &vo.WorkingMemorySpec{
		Query:             s.Query,
		City:              slices.Clone(s.Cities),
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

// Clone 复制规格，避免扩大与排除改写调用方数据
func (s *SearchSpec) Clone() *SearchSpec {
	if s == nil {
		return nil
	}
	clone := *s
	clone.Cities = slices.Clone(s.Cities)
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
		return tag.Kind == kind && tag.Polarity == polarity && !tag.IsMemoryArtist()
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

// hasIncludeKind 判断标签集合中是否存在指定维度的正向标签
func hasIncludeKind(tags []*vo.TagCondition, kind enum.TagKind) bool {
	return slices.ContainsFunc(tags, func(tag *vo.TagCondition) bool {
		return tag.Kind == kind && tag.Polarity == enum.TagPolarityInclude
	})
}

// includeTags 过滤出正向标签，排除标签只在本地过滤；艺人的记忆偏好只参与排序，不下推为检索条件
func includeTags(tags []*vo.TagCondition) []*vo.TagCondition {
	return utils.Filter(tags, func(tag *vo.TagCondition) bool {
		return tag.Polarity == enum.TagPolarityInclude && !tag.IsMemoryArtist()
	})
}
