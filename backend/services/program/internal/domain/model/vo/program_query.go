// Package vo 定义 program 查询侧的原始参数与查询入参（归一化）
package vo

import (
	"strings"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

// maxCities 单次检索允许的最大城市数，避免无界 IN 条件
const maxCities = 8

// SearchProgramsParams 节目检索的协议无关原始参数，日期与金额沿用协议侧字符串表示
type SearchProgramsParams struct {
	Keyword  string
	Cities   []string
	Genres   []string
	Venues   []string
	Artists  []string
	DateFrom string
	DateTo   string
	PriceMin string
	PriceMax string
	Page     int
	PageSize int
	Sort     string
	SortDir  string
}

// ProgramQuery 检索领域入参
type ProgramQuery struct {
	Keyword   string
	Cities    []string
	Genres    []string
	Venues    []string
	Artists   []string
	DateFrom  time.Time
	DateTo    time.Time
	NotBefore time.Time
	PriceMin  *common.Decimal
	PriceMax  *common.Decimal
	Page      int
	PageSize  int
	Sort      enum.ProgramSort
	SortDir   enum.SortDirection
}

// NewProgramQuery 归一并校验原始检索参数
func NewProgramQuery(p *SearchProgramsParams) (*ProgramQuery, error) {
	from, to, err := utils.ParseDateRange(p.DateFrom, p.DateTo)
	if err != nil {
		return nil, common.ErrInvalidParam
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return nil, common.ErrInvalidParam
	}
	minPrice, err := parsePrice(p.PriceMin)
	if err != nil {
		return nil, err
	}
	maxPrice, err := parsePrice(p.PriceMax)
	if err != nil {
		return nil, err
	}
	if minPrice != nil && maxPrice != nil && minPrice.GreaterThan(*maxPrice) {
		return nil, common.ErrInvalidParam
	}

	sort := enum.NormalizeProgramSort(p.Sort)
	sortDir := enum.NormalizeSortDirection(p.SortDir)
	if sort == enum.ProgramSortDefault {
		// 默认排序的字段已含固定方向，方向参数对它不生效，归一为 asc 以免出现"声明了却不生效"的残留值
		sortDir = enum.SortDirectionAsc
	}

	return &ProgramQuery{
		Keyword:  strings.TrimSpace(p.Keyword),
		Cities:   utils.Limit(utils.NormalizeValues(p.Cities, false), maxCities),
		Genres:   utils.NormalizeValues(p.Genres, true),
		Venues:   utils.NormalizeValues(p.Venues, false),
		Artists:  utils.NormalizeValues(p.Artists, false),
		DateFrom: from,
		DateTo:   to,
		PriceMin: minPrice,
		PriceMax: maxPrice,
		Page:     p.Page,
		PageSize: p.PageSize,
		Sort:     sort,
		SortDir:  sortDir,
	}, nil
}

// parsePrice 解析非负十进制金额；空串表示未传
func parsePrice(raw string) (*common.Decimal, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	value, err := common.NewFromString(raw)
	if err != nil || value.IsNegative() {
		return nil, common.ErrInvalidParam
	}
	return utils.Pointer(value), nil
}
