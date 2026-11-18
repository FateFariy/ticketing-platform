package vo

import "time"

// DelayCancelPayload 延迟取消订单消息 payload，消费方按订单号处理超时取消
type DelayCancelPayload struct {
	OrderNo int64     `json:"orderNo"` // 订单号
	DueAt   time.Time `json:"dueAt"`   // 业务截止时间，中继据此计算延迟队列到期时刻
}

// RemainingDelay 计算相对当前时刻还需等待的投递延迟，已到期或缺失截止时间返回 0
func (p *DelayCancelPayload) RemainingDelay(now time.Time) time.Duration {
	return max(0, p.DueAt.Sub(now))
}
