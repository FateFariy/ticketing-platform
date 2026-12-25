// Package api 定义 program 服务的 HTTP 协议层
package api

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// SearchProgramsReq 节目检索请求
type SearchProgramsReq struct {
	Keyword  string   `json:"keyword,optional"`  // 标题子串
	City     string   `json:"city,optional"`     // 城市，包含匹配
	Genres   []string `json:"genres,optional"`   // 类型，多值 OR，逗号分隔
	Venues   []string `json:"venues,optional"`   // 场馆，多值 OR，逗号分隔
	Artists  []string `json:"artists,optional"`  // 艺人，多值 OR，逗号分隔
	DateFrom string   `json:"dateFrom,optional"` // YYYY-MM-DD，UTC+8
	DateTo   string   `json:"dateTo,optional"`   // YYYY-MM-DD，UTC+8
	PriceMin string   `json:"priceMin,optional"` // 元，十进制字符串
	PriceMax string   `json:"priceMax,optional"` // 元，十进制字符串
	Page     int      `json:"page,optional"`     // 页码，从 1 起，默认 1
	PageSize int      `json:"pageSize,optional"` // 每页条数，默认 20、最大 50
	Sort     string   `json:"sort,optional"`     // 排序字段，default / time / price，非识别按 default
	SortDir  string   `json:"sortDir,optional"`  // 排序方向，asc / desc，非识别按 asc
}

// ShowTimeItem 场次条目
type ShowTimeItem struct {
	ShowTimeId int64  `json:"showTimeId,string"`
	ShowTime   string `json:"showTime"` // UTC+8 字符串
}

// ProgramCategoryItem 票档条目
type ProgramCategoryItem struct {
	TicketCategoryId int64          `json:"ticketCategoryId,string"`
	Name             string         `json:"name"`
	Price            common.Decimal `json:"price"` // 十进制字符串
	Total            int64          `json:"total"`
	Remain           int64          `json:"remain"`
	ShowTimeId       int64          `json:"showTimeId,string"`
}

// ProgramSummaryItem 节目摘要条目
type ProgramSummaryItem struct {
	ProgramId     int64                  `json:"programId,string"`
	Title         string                 `json:"title"`
	City          string                 `json:"city"`
	Venue         string                 `json:"venue"`
	Artists       []string               `json:"artists"`
	Genres        []string               `json:"genres"`
	Listed        int32                  `json:"listed"`
	SaleStartTime string                 `json:"saleStartTime"`
	LimitPerUser  int32                  `json:"limitPerUser"`
	ShowTime      string                 `json:"showTime"`
	ImageUrl      string                 `json:"imageUrl"` // 节目海报图 URL
	MinPrice      common.Decimal         `json:"minPrice"` // 十进制字符串
	MaxPrice      common.Decimal         `json:"maxPrice"` // 十进制字符串
	ShowTimes     []*ShowTimeItem        `json:"showTimes"`
	Categories    []*ProgramCategoryItem `json:"categories"`
}

// SearchProgramsResp 节目检索响应
type SearchProgramsResp struct {
	Programs []*ProgramSummaryItem `json:"programs"` // 空结果返回 []
	Total    int64                 `json:"total"`    // 满足过滤条件（不含分页）的命中总数
}

// GetProgramDetailReq 节目详情请求
type GetProgramDetailReq struct {
	ProgramId int64 `path:"programId"`
	UserId    int64 `form:"userId,optional"`
}

// ProgramDetailItem 节目详情条目
type ProgramDetailItem struct {
	*ProgramSummaryItem
	Description     string   `json:"description"`
	DetailImageUrls []string `json:"detailImageUrls"` // 详情图片地址数组
	IsFavorite      bool     `json:"isFavorite"`      // 当前用户是否已收藏该节目
}

// GetProgramDetailResp 节目详情响应
type GetProgramDetailResp struct {
	Program *ProgramDetailItem `json:"program"`
}

// RemainReq 票档余量请求
type RemainReq struct {
	ProgramId        int64 `path:"programId"`
	TicketCategoryId int64 `path:"ticketCategoryId"`
}

// RemainResp 票档余量响应
type RemainResp struct {
	Remain int64 `json:"remain"`
}

// ProgramTypeItem 类型树节点条目
type ProgramTypeItem struct {
	TypeId   int64              `json:"typeId,string"`   // 类型 ID，字符串输出避免精度丢失
	ParentId int64              `json:"parentId,string"` // 父类型 ID，0 表示根
	Name     string             `json:"name"`            // 类型名称
	Children []*ProgramTypeItem `json:"children"`        // 子类型，无子节点时为空数组
}

// ListProgramTypesResp 类型树响应
type ListProgramTypesResp struct {
	Types []*ProgramTypeItem `json:"types"` // 顶层根类型，空结果返回 []
}
