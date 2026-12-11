package vo

import (
	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

// InitCategoryInput 单个票档的初始化入参
type InitCategoryInput struct {
	TicketCategoryId int64          // 票档 ID
	Total            int64          // 总票数，必须与座位数一致
	Price            common.Decimal // 票档单价（元）
	Seats            []*entity.Seat // 座位静态属性
}

// InitProgramInput 节目库存初始化入参
type InitProgramInput struct {
	ProgramId  int64                // 节目 ID
	Categories []*InitCategoryInput // 节目下全部票档
}

// LockSeatsInput 锁座入参
type LockSeatsInput struct {
	ProgramId        int64               // 节目 ID
	TicketCategoryId int64               // 票档 ID
	Type             enum.SeatSelectType // 锁座方式
	SeatIds          []int64             // 指定座位 ID，随机分配时为空
	Count            int64               // 购票数量
	Price            common.Decimal      // 票档单价（元）
	UserId           int64               // 下单用户 ID
	Identifier       string              // 订单标识，写入占用者
}

// LockedSeat 锁定的座位
type LockedSeat struct {
	SeatId           int64          // 座位 ID
	RowNo            int32          // 排号
	ColNo            int32          // 列号
	Price            common.Decimal // 座位单价（元）
	TicketCategoryId int64          // 票档 ID
}

// LockSeatsOutput 锁座结果
type LockSeatsOutput struct {
	Seats        []*LockedSeat // 已锁定座位
	BeforeRemain int64         // 变更前余量
	AfterRemain  int64         // 变更后余量
}

// OperateSeatsInput 释放或确认座位入参
type OperateSeatsInput struct {
	ProgramId        int64                // 节目 ID
	TicketCategoryId int64                // 票档 ID
	OrderNo          int64                // 订单号
	UserId           int64                // 用户 ID
	Status           enum.SeatOperateType // 座位操作类型
	SeatIds          []int64              // 座位 ID
}

// OperateSeatsOutput 释放或确认结果
type OperateSeatsOutput struct {
	BeforeRemain int64 // 变更前余量
	AfterRemain  int64 // 变更后余量
}

// GetLockResultInput 锁座结果回查入参
type GetLockResultInput struct {
	ProgramId        int64 // 节目 ID
	OrderNo          int64 // 订单号，与锁座时的 identifier 一致
	TicketCategoryId int64 // 票档 ID，与锁座时一致，用于定位订单座位索引
}

// GetLockResultOutput 锁座结果回查出参
type GetLockResultOutput struct {
	State enum.LockResultState // 三态结果
	Seats []*LockedSeat        // 仅 locked 时返回
}
