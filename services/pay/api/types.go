// Package api 定义 pay 服务的 HTTP 协议层 DTO
package api

// PayNotifyReq 模拟渠道回调请求
type PayNotifyReq struct {
	TradeNo string `json:"tradeNo"`
}
