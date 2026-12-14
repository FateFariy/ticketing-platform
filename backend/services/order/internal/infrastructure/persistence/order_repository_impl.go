// Package persistence 提供订单仓储的 GORM 实现
package persistence

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	errorx "github.com/swiftbit/ticketing-platform/services/order/internal/error"
	"github.com/swiftbit/ticketing-platform/services/order/internal/infrastructure/persistence/model"
)

// TicketOrderRepositoryImpl 订单仓储实现，事务由 TxManager 统一管理
type TicketOrderRepositoryImpl struct {
	*infra.TxManager
}

// 编译期断言：实现领域端口接口
var _ adapter.TicketOrderRepository = (*TicketOrderRepositoryImpl)(nil)

// NewTicketOrderRepository 构造订单仓储
func NewTicketOrderRepository(tx *infra.TxManager) *TicketOrderRepositoryImpl {
	return &TicketOrderRepositoryImpl{TxManager: tx}
}

// InsertOrder 写入订单头
func (r *TicketOrderRepositoryImpl) InsertOrder(ctx context.Context, order *entity.Order) error {
	if err := r.DBWithContext(ctx).Create(&model.Order{
		OrderNo:                 order.OrderNo,
		UserId:                  order.UserId,
		ProgramId:               order.ProgramId,
		ProgramTicketCategoryId: order.TicketCategoryId,
		TicketCount:             order.TicketCount,
		OrderPrice:              order.OrderPrice,
		PayChannel:              order.PayChannel,
		OrderStatus:             int8(order.OrderStatus),
		PayDeadline:             order.PayDeadline,
	}).Error; err != nil {
		return fmt.Errorf("写入订单 %d: %w", order.OrderNo, err)
	}
	return nil
}

// InsertOrderTickets 批量写入座位明细
func (r *TicketOrderRepositoryImpl) InsertOrderTickets(ctx context.Context, tickets []*entity.OrderTicket) error {
	if len(tickets) == 0 {
		return nil
	}
	rows := utils.Map(tickets, func(t *entity.OrderTicket) *model.OrderTicket {
		return &model.OrderTicket{
			OrderNo:          t.OrderNo,
			UserId:           t.UserId,
			ProgramId:        t.ProgramId,
			TicketCategoryId: t.TicketCategoryId,
			SeatId:           t.SeatId,
			SeatRow:          t.RowNo,
			SeatCol:          t.ColNo,
			Price:            t.Price,
			OrderStatus:      int8(t.OrderStatus),
		}
	})
	if err := r.DBWithContext(ctx).Create(&rows).Error; err != nil {
		return fmt.Errorf("写入订单座位明细: %w", err)
	}
	return nil
}

// SelectOrderByNo 按订单号查询订单头，不存在返回 4001
func (r *TicketOrderRepositoryImpl) SelectOrderByNo(ctx context.Context, orderNo int64) (*entity.Order, error) {
	var order entity.Order
	if err := r.DBWithContext(ctx).Model(&model.Order{}).
		Where("order_no = ?", orderNo).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorx.ErrOrderNotFound.Format(orderNo)
		}
		return nil, fmt.Errorf("查询订单 %d: %w", orderNo, err)
	}
	return &order, nil
}

// ListOrderTickets 按订单号读取座位明细
func (r *TicketOrderRepositoryImpl) ListOrderTickets(ctx context.Context, orderNo int64) ([]*entity.OrderTicket, error) {
	tickets := make([]*entity.OrderTicket, 0)
	if err := r.DBWithContext(ctx).Model(&model.OrderTicket{}).
		Where("order_no = ?", orderNo).Order("id ASC").Find(&tickets).Error; err != nil {
		return nil, fmt.Errorf("查询订单 %d 座位明细: %w", orderNo, err)
	}
	return tickets, nil
}

// ListOrders 按用户倒序查询订单头，status = -1 表示全部状态，page 从 1 开始
func (r *TicketOrderRepositoryImpl) ListOrders(ctx context.Context, userId int64, status int32, page, pageSize int32) ([]*entity.Order, error) {
	query := r.DBWithContext(ctx).Model(&model.Order{}).Where("user_id = ?", userId)
	if status >= 0 {
		query = query.Where("order_status = ?", status)
	}
	orders := make([]*entity.Order, 0, pageSize)
	if err := query.Order("created_at DESC").
		Scopes(utils.Paginate(page, pageSize)).
		Find(&orders).Error; err != nil {
		return nil, fmt.Errorf("查询用户 %d 订单列表: %w", userId, err)
	}
	return orders, nil
}

// CountOrders 按用户与状态过滤统计订单总数，status = -1 表示全部状态
func (r *TicketOrderRepositoryImpl) CountOrders(ctx context.Context, userId int64, status int32) (int64, error) {
	query := r.DBWithContext(ctx).Model(&model.Order{}).Where("user_id = ?", userId)
	if status >= 0 {
		query = query.Where("order_status = ?", status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return 0, fmt.Errorf("统计用户 %d 订单总数: %w", userId, err)
	}
	return total, nil
}

// UpdateOrder 按订单号通用更新订单头，只写入 order 中的非零业务字段
func (r *TicketOrderRepositoryImpl) UpdateOrder(ctx context.Context, orderNo int64, order *entity.Order) error {
	if err := r.DBWithContext(ctx).Model(&model.Order{}).
		Where("order_no = ?", orderNo).
		Updates(&model.Order{
			ProgramId:               order.ProgramId,
			ProgramTicketCategoryId: order.TicketCategoryId,
			OrderPrice:              order.OrderPrice,
			OrderStatus:             int8(order.OrderStatus),
			PayChannel:              order.PayChannel,
		}).Error; err != nil {
		return fmt.Errorf("更新订单 %d: %w", orderNo, err)
	}
	return nil
}

// UpdateOrderStatus 条件更新订单头状态，只有当前状态等于 expect 才写入并返回 1 行
func (r *TicketOrderRepositoryImpl) UpdateOrderStatus(ctx context.Context, orderNo int64,
	expect, target enum.OrderStatus) (int64, error) {
	result := r.DBWithContext(ctx).Model(&model.Order{}).
		Where("order_no = ? AND order_status = ?", orderNo, expect).
		Update("order_status", target)
	if result.Error != nil {
		return 0, fmt.Errorf("更新订单 %d 状态: %w", orderNo, result.Error)
	}
	return result.RowsAffected, nil
}

// ListActiveTicketCounts 查询同一用户同一节目未取消、未退款订单的票数，键为订单号，值为票数
func (r *TicketOrderRepositoryImpl) ListActiveTicketCounts(ctx context.Context, userId, programId int64) (map[int64]int64, error) {
	var rows []*struct {
		OrderNo     int64 `gorm:"column:order_no"`
		TicketCount int64 `gorm:"column:ticket_count"`
	}
	if err := r.DBWithContext(ctx).Model(&model.Order{}).
		Where("user_id = ? AND program_id = ? AND order_status IN ?",
			userId, programId, []enum.OrderStatus{enum.OrderStatusNoPay, enum.OrderStatusPayed}).
		Select("order_no, ticket_count").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询用户 %d 节目 %d 有效订单票数: %w", userId, programId, err)
	}
	counts := make(map[int64]int64, len(rows))
	for _, row := range rows {
		counts[row.OrderNo] = row.TicketCount
	}
	return counts, nil
}
