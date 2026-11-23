// Package vo 定义订单领域值对象
package vo

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

const (
	idemCreateKeyTemplate = "idem:create:%s" // 创建订单幂等键模板
)

// OrderCommand 创建订单命令
type OrderCommand struct {
	UserId           int64
	ProgramId        int64
	TicketCategoryId int64
	Type             enum.SeatSelectType // 锁座方式
	SeatIds          []int64
	Count            int64
	Price            common.Decimal // 座位单价（元）
	TicketUserIds    []int64
}

// IdempotencyKey 生成创建订单幂等键：指定座位取排序去重后的座位 ID 集合，随机分配取购买数量（固定 1）
func (c *OrderCommand) IdempotencyKey() string {
	parts := []string{
		strconv.FormatInt(c.UserId, 10),
		strconv.FormatInt(c.ProgramId, 10),
		strconv.FormatInt(c.TicketCategoryId, 10),
	}
	parts = append(parts, c.seatSignature()...)
	return fmt.Sprintf(idemCreateKeyTemplate, utils.HashParts(parts...))
}

func (c *OrderCommand) seatSignature() []string {
	if c.Type == enum.SeatSelectRandom {
		return []string{"count", strconv.FormatInt(c.Count, 10)}
	}
	seats := slices.Clone(c.SeatIds)
	slices.Sort(seats)
	seats = slices.Compact(seats)
	signature := make([]string, 0, len(seats)+1)
	signature = append(signature, "seats")
	for _, seat := range seats {
		signature = append(signature, strconv.FormatInt(seat, 10))
	}
	return signature
}

// SeatSelection 锁座入参
type SeatSelection struct {
	OrderNo          int64
	UserId           int64
	ProgramId        int64
	TicketCategoryId int64
	Type             enum.SeatSelectType
	SeatIds          []int64
	Count            int64
	Price            common.Decimal
}

// LockedSeat 锁座结果中的座位信息
type LockedSeat struct {
	SeatId           int64          `json:"seatId"`           // 座位 ID
	RowNo            int32          `json:"rowNo"`            // 排号
	ColNo            int32          `json:"colNo"`            // 列号
	Price            common.Decimal `json:"price"`            // 座位单价（元）
	TicketCategoryId int64          `json:"ticketCategoryId"` // 票档 ID
}
