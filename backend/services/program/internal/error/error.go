// Package error 定义 program 服务专属错误码段（3xxx）
package error

import "github.com/swiftbit/ticketing-platform/pkg/common"

var (
	ErrProgramNotFound        = common.NewBizError(3001, "节目不存在")
	ErrSeatNotFound           = common.NewBizError(3002, "座位不存在")
	ErrRemainNotEnough        = common.NewBizError(3003, "余票不足")
	ErrSeatOccupied           = common.NewBizError(3004, "座位已锁定")
	ErrSeatSold               = common.NewBizError(3005, "座位已售")
	ErrPriceMismatch          = common.NewBizError(3006, "价格异常")
	ErrTicketCategoryNotFound = common.NewBizError(3007, "票档不存在")
	ErrStockInitMismatch      = common.NewBizError(3008, "库存初始化数据不一致")
)
