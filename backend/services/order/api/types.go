// Package api 定义 order 服务的 HTTP 协议层 DTO
package api

import "github.com/swiftbit/ticketing-platform/pkg/common"

// CreateOrderReq 创建订单请求，用户标识取自身份上下文
type CreateOrderReq struct {
	ProgramId        int64          `json:"programId,string"`
	TicketCategoryId int64          `json:"ticketCategoryId,string"`
	Type             int32          `json:"type"` // 1 指定座位 2 随机分配（count 固定 1）
	SeatIds          []int64        `json:"seatIds"`
	Count            int64          `json:"count"`
	Price            common.Decimal `json:"price"` // 座位单价（元），十进制字符串
	TicketUserIds    []int64        `json:"ticketUserIds"`
}

// CreateOrderResp 创建订单响应
type CreateOrderResp struct {
	OrderNo    int64          `json:"orderNo,string"`
	Status     int32          `json:"status"`
	OrderPrice common.Decimal `json:"orderPrice"`
}

// ListOrdersReq 订单列表请求，用户标识取自身份上下文
type ListOrdersReq struct {
	Status   int32 `form:"status,default=-1"`   // -1 表示全部状态
	PageSize int32 `form:"pageSize,default=20"` // 每页条数，默认 20，上限 50
	Page     int32 `form:"page,default=1"`      // 页码，从 1 开始，默认 1
}

// OrderItem 订单列表条目
type OrderItem struct {
	OrderNo          int64          `json:"orderNo,string"`
	ProgramId        int64          `json:"programId,string"`
	TicketCategoryId int64          `json:"ticketCategoryId,string"`
	Status           int32          `json:"status"`
	OrderPrice       common.Decimal `json:"orderPrice"`
	CreatedAt        string         `json:"createdAt"`    // UTC+8 字符串
	Title            string         `json:"title"`        // 节目标题
	ImageUrl         string         `json:"imageUrl"`     // 节目海报地址
	City             string         `json:"city"`         // 城市
	Venue            string         `json:"venue"`        // 场馆
	CategoryName     string         `json:"categoryName"` // 票档名称
	TicketCount      int32          `json:"ticketCount"`  // 票数
}

// ListOrdersResp 订单列表响应，空列表返回 []
type ListOrdersResp struct {
	List  []*OrderItem `json:"list"`
	Total int64        `json:"total"` // 满足过滤条件的订单总数
}

// GetOrderReq 订单详情请求，用户标识取自身份上下文
type GetOrderReq struct {
	OrderNo int64 `path:"orderNo"`
}

// OrderTicketItem 订单座位明细条目
type OrderTicketItem struct {
	SeatId           int64          `json:"seatId,string"`
	RowNo            int32          `json:"rowNo"`
	ColNo            int32          `json:"colNo"`
	Price            common.Decimal `json:"price"`
	TicketCategoryId int64          `json:"ticketCategoryId,string"`
	CategoryName     string         `json:"categoryName"` // 票档名称，未命中为空串
}

// OrderResp 订单详情响应
type OrderResp struct {
	OrderNo     int64              `json:"orderNo,string"`
	ProgramId   int64              `json:"programId,string"`
	Status      int32              `json:"status"`
	OrderPrice  common.Decimal     `json:"orderPrice"`
	CreatedAt   string             `json:"createdAt"`   // UTC+8 字符串
	PayDeadline string             `json:"payDeadline"` // 支付截止时间，UTC+8 字符串
	PayChannel  string             `json:"payChannel"`  // 支付渠道，未发起过支付为空串
	Title       string             `json:"title"`       // 节目标题，未命中为空串
	ImageUrl    string             `json:"imageUrl"`    // 节目海报地址，未配置为空串
	Venue       string             `json:"venue"`       // 场馆
	City        string             `json:"city"`        // 城市
	ShowTime    string             `json:"showTime"`    // 演出时间，UTC+8 字符串
	Tickets     []*OrderTicketItem `json:"tickets"`
}

// PayOrderReq 模拟支付请求，渠道必填
type PayOrderReq struct {
	OrderNo int64  `path:"orderNo"`
	Channel string `json:"channel"` // 支付渠道
}

// PayOrderResp 发起支付响应，携带 pay 返回的支付链接
type PayOrderResp struct {
	PayUrl string `json:"payUrl"`
}

// CancelOrderReq 取消订单请求，用户标识取自身份上下文
type CancelOrderReq struct {
	OrderNo int64 `path:"orderNo"`
}

// CancelOrderResp 取消订单响应
type CancelOrderResp struct {
	OrderNo int64 `json:"orderNo,string"`
}

// RefundOrderReq 主动退款请求，用户标识取自身份上下文
type RefundOrderReq struct {
	OrderNo int64 `path:"orderNo"`
}

// RefundOrderResp 主动退款响应
type RefundOrderResp struct {
	OrderNo int64 `json:"orderNo,string"`
}
