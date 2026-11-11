// Package storage 实现 program 服务的 Redis 只读余量投影
package storage

import "fmt"

const seatRemainKeyTmpl = "program:ticket:remain:%d:%d"

// SeatRemainKey 拼装票档余量 Key
func SeatRemainKey(programId, ticketCategoryId int64) string {
	return fmt.Sprintf(seatRemainKeyTmpl, programId, ticketCategoryId)
}
