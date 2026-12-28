// Package aggregate 定义 program 查询侧领域聚合，承载聚合根与其组成部分
package aggregate

import (
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
)

// Program 节目聚合：聚合根 Program 与其场次、票档集合，附实时余量快照与收藏状态
type Program struct {
	Program    *entity.Program
	ShowTimes  []*entity.ShowTime
	Categories []*entity.TicketCategory
	Remains    map[int64]int64 // categoryID -> 实时余量
	IsFavorite bool            // 仅详情链路按当前用户填充，其余链路为 false
}
