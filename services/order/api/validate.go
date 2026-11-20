package api

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
)

const (
	purchaseTypeSpecified int32 = 1
	purchaseTypeRandom    int32 = 2
	maxSeatsPerOrder      int64 = 6
)

// Validate 校验创建订单参数：购买方式、座位/随机分配数量约束、购票人与 userId
func (r *CreateOrderReq) Validate() error {
	if r.UserId <= 0 || r.ProgramId <= 0 || r.TicketCategoryId <= 0 {
		return common.ErrInvalidParam
	}
	if r.Type != purchaseTypeSpecified && r.Type != purchaseTypeRandom {
		return common.ErrInvalidParam
	}
	if r.Type == purchaseTypeSpecified && (len(r.SeatIds) == 0 || int64(len(r.SeatIds)) > maxSeatsPerOrder) {
		return common.ErrInvalidParam
	}
	if r.Type == purchaseTypeRandom && r.Count != 1 {
		return common.ErrInvalidParam
	}
	if len(r.TicketUserIds) == 0 {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验列表参数
func (r *ListOrdersReq) Validate() error {
	if r.UserId <= 0 || r.Page <= 0 {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验详情参数
func (r *GetOrderReq) Validate() error {
	if r.OrderNo <= 0 || r.UserId <= 0 {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验模拟支付参数
func (r *PayOrderReq) Validate() error {
	if r.OrderNo <= 0 || r.Channel == "" {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验取消参数
func (r *CancelOrderReq) Validate() error {
	if r.OrderNo <= 0 {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验主动退款参数
func (r *RefundOrderReq) Validate() error {
	if r.OrderNo <= 0 || r.UserId <= 0 {
		return common.ErrInvalidParam
	}
	return nil
}
