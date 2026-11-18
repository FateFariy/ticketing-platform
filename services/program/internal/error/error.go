// Package error 定义 program 服务专属错误码段（3xxx）
package error

import "github.com/swiftbit/ticketing-platform/pkg/common"

var (
	ErrProgramNotFound        = common.NewBizError(3001, "节目不存在")
	ErrSeatNotFound           = common.NewBizError(3002, "座位不存在")
	ErrRemainNotEnough        = common.NewBizError(3003, "余票不足")
	ErrSeatOccupied           = common.NewBizError(3004, "座位已锁定")
	ErrSeatSold               = common.NewBizError(3005, "座位已售")
	ErrNoAdjacentSeat         = common.NewBizError(3006, "无相邻座位")
	ErrPriceMismatch          = common.NewBizError(3007, "价格异常")
	ErrTicketCategoryNotFound = common.NewBizError(3008, "票档不存在")
	ErrRestoreInProgress      = common.NewBizError(3009, "库存恢复中，请稍后重试")
	ErrStockRecordNotFound    = common.NewBizError(3010, "库存流水不存在")
	ErrStockInitMismatch      = common.NewBizError(3011, "库存初始化数据不一致")
)
