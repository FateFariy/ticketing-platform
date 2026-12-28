package storage

import (
	"fmt"

	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

const (
	seatNoSoldKeyTemplate    = "program:seat:no_sold:%d:%d"
	seatLockKeyTemplate      = "program:seat:lock:%d:%d"
	seatSoldKeyTemplate      = "program:seat:sold:%d:%d"
	seatPriceKeyTemplate     = "program:ticket:price:%d"
	seatRemainKeyTemplate    = "program:ticket:remain:%d"
	seatOrderLockIndexKeyTpl = "program:seat:order:%d:%d:%s" // programId, categoryId, identifier
	seatOrderFailedKeyTpl    = "program:seat:failed:%d:%s"   // programId, identifier；失败标记不含票档
)

// seatKeys 座位库存 Redis Key 构造器
type seatKeys vo.OperateSeatsInput

// NoSold 可售池 Hash Key
func (k seatKeys) NoSold() string {
	return fmt.Sprintf(seatNoSoldKeyTemplate, k.ProgramId, k.TicketCategoryId)
}

// Lock 锁定池 Hash Key
func (k seatKeys) Lock() string {
	return fmt.Sprintf(seatLockKeyTemplate, k.ProgramId, k.TicketCategoryId)
}

// Sold 已售池 Hash Key
func (k seatKeys) Sold() string {
	return fmt.Sprintf(seatSoldKeyTemplate, k.ProgramId, k.TicketCategoryId)
}

// Remain 余量 Hash Key（field 为票档 ID）
func (k seatKeys) Remain() string {
	return fmt.Sprintf(seatRemainKeyTemplate, k.ProgramId)
}

// Price 票档单价 Hash Key（field 为票档 ID）
func (k seatKeys) Price() string {
	return fmt.Sprintf(seatPriceKeyTemplate, k.ProgramId)
}

// OrderIndex 订单座位索引 Hash Key（field 为 seatId，value 为 row:col:price），
// identifier 为订单标识字符串
func (k seatKeys) OrderIndex(identifier string) string {
	return fmt.Sprintf(seatOrderLockIndexKeyTpl, k.ProgramId, k.TicketCategoryId, identifier)
}

// Failed 锁座失败标记 String Key，只依赖 programId 与 identifier，回查无需票档即可构造
func (k seatKeys) Failed(identifier string) string {
	return fmt.Sprintf(seatOrderFailedKeyTpl, k.ProgramId, identifier)
}
