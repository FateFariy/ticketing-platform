package vo

// SeatTaskPayload 座位任务消息 payload，座位集合在写入任务时固化，派发时不再回查订单明细
type SeatTaskPayload struct {
	OrderNo          int64   `json:"orderNo"`          // 订单号
	UserId           int64   `json:"userId"`           // 下单用户 ID
	ProgramId        int64   `json:"programId"`        // 节目 ID
	TicketCategoryId int64   `json:"ticketCategoryId"` // 票档 ID
	SeatIds          []int64 `json:"seatIds"`          // 座位集合
}
