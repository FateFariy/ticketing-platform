package vo

import (
	"slices"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
)

// SearchSpec 检索规格：工具内部使用的强类型条件，时间与金额为领域类型
type SearchSpec struct {
	Query             string          `json:"query,omitempty"`             // 自由文本检索词
	City              string          `json:"city,omitempty"`              // 城市
	Tags              []TagCondition  `json:"tags"`                        // nil 未指定，[] 明确不限
	DateFrom          *time.Time      `json:"dateFrom,omitempty"`          // nil 表示未指定
	DateTo            *time.Time      `json:"dateTo,omitempty"`            // nil 表示未指定
	PriceMax          *common.Decimal `json:"priceMax,omitempty"`          // 元；nil 表示不限
	ExcludeProgramIds []int64         `json:"excludeProgramIds,omitempty"` // 相似推荐时排除的节目
}

// AppliedSpec 生效规格的边界表示：时间与金额一律字符串，用于事件回传与基线缓存
type AppliedSpec struct {
	Spec      AppliedSearchSpec `json:"spec"`      // 生效条件
	UpdatedAt string            `json:"updatedAt"` // YYYY-MM-DD HH:mm:ss，UTC+8
}

// AppliedSearchSpec 生效条件的边界字段，时间与金额均为字符串
type AppliedSearchSpec struct {
	Query    string         `json:"query,omitempty"`    // 自由文本检索词
	City     string         `json:"city,omitempty"`     // 城市
	Tags     []TagCondition `json:"tags"`               // nil 未指定，[] 明确不限
	DateFrom string         `json:"dateFrom,omitempty"` // YYYY-MM-DD HH:mm:ss，UTC+8
	DateTo   string         `json:"dateTo,omitempty"`   // YYYY-MM-DD HH:mm:ss，UTC+8
	PriceMax string         `json:"priceMax,omitempty"` // 元，十进制字符串
}

// ToApplied 把领域规格转为边界表示；时间按 UTC+8 的 YYYY-MM-DD HH:mm:ss 输出，金额按十进制字符串输出
func (s *SearchSpec) ToApplied() *AppliedSpec {
	if s == nil {
		return nil
	}
	applied := &AppliedSearchSpec{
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
	return &AppliedSpec{Spec: *applied, UpdatedAt: utils.FormatDateTime(time.Now())}
}

// ToSpec 把边界表示还原为领域规格；接收者为 nil 或时间、金额解析失败时对应字段留空
func (a *AppliedSpec) ToSpec() *SearchSpec {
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
