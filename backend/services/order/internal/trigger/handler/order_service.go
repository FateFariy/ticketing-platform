// Package handler 实现 order 服务的 HTTP 业务入口
package handler

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/order/api"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// OrderService order 服务的 HTTP 业务实现
type OrderService struct {
	orderLogic logic.TicketOrderLogic
}

var _ api.HTTPServer = (*OrderService)(nil)

// NewOrderService 构造 HTTP 业务实现
func NewOrderService(orderLogic logic.TicketOrderLogic) *OrderService {
	return &OrderService{orderLogic: orderLogic}
}

// CreateOrder 创建订单，用户标识取自鉴权上下文
func (s *OrderService) CreateOrder(ctx context.Context, req *api.CreateOrderReq) (*api.CreateOrderResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	order, err := s.orderLogic.CreateOrder(ctx, &vo.OrderCommand{
		UserId:           userId,
		ProgramId:        req.ProgramId,
		TicketCategoryId: req.TicketCategoryId,
		Type:             enum.SeatSelectType(req.Type),
		SeatIds:          req.SeatIds,
		Count:            req.Count,
		Price:            req.Price,
		TicketUserIds:    req.TicketUserIds,
	})
	if err != nil {
		return nil, err
	}
	return &api.CreateOrderResp{
		OrderNo: order.Order.OrderNo, Status: int32(order.Order.OrderStatus), OrderPrice: order.Order.OrderPrice,
	}, nil
}

// ListOrders 查询当前登录用户的订单列表
func (s *OrderService) ListOrders(ctx context.Context, req *api.ListOrdersReq) (*api.ListOrdersResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	items, total, err := s.orderLogic.ListOrderViews(ctx, userId, req.Status, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	return &api.ListOrdersResp{
		List:  utils.Map(items, toOrderItem),
		Total: total,
	}, nil
}

// GetOrder 查询当前登录用户的订单详情
func (s *OrderService) GetOrder(ctx context.Context, req *api.GetOrderReq) (*api.OrderResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	order, err := s.orderLogic.GetOrder(ctx, req.OrderNo, userId)
	if err != nil {
		return nil, err
	}
	categoryNames := utils.MapBy(order.Program.Categories, func(c *vo.CategoryBrief) (int64, string) {
		return c.TicketCategoryId, c.Name
	})
	return &api.OrderResp{
		OrderNo:     order.Order.OrderNo,
		ProgramId:   order.Order.ProgramId,
		Status:      int32(order.Order.OrderStatus),
		OrderPrice:  order.Order.OrderPrice,
		CreatedAt:   utils.FormatDateTime(order.Order.CreatedAt),
		PayDeadline: utils.FormatDateTime(order.Order.PayDeadline),
		PayChannel:  order.Order.PayChannel,
		Title:       order.Program.Title,
		ImageUrl:    order.Program.ImageUrl,
		Venue:       order.Program.Venue,
		City:        order.Program.City,
		ShowTime:    order.Program.ShowTime,
		Tickets: utils.Map(order.Tickets, func(u *entity.OrderTicket) *api.OrderTicketItem {
			return toOrderTicketItem(u, categoryNames[u.TicketCategoryId])
		}),
	}, nil
}

// PayOrder 调 pay 发起支付，返回支付链接；归属按上下文用户校验
func (s *OrderService) PayOrder(ctx context.Context, req *api.PayOrderReq) (*api.PayOrderResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	payUrl, err := s.orderLogic.PayOrder(ctx, req.OrderNo, userId, req.Channel)
	if err != nil {
		return nil, err
	}
	return &api.PayOrderResp{PayUrl: payUrl}, nil
}

// CancelOrder 取消当前登录用户的订单
func (s *OrderService) CancelOrder(ctx context.Context, req *api.CancelOrderReq) (*api.CancelOrderResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	if err := s.orderLogic.CancelOrderByUser(ctx, req.OrderNo, userId); err != nil {
		return nil, err
	}
	return &api.CancelOrderResp{OrderNo: req.OrderNo}, nil
}

// RefundOrder 对当前登录用户的订单主动退款
func (s *OrderService) RefundOrder(ctx context.Context, req *api.RefundOrderReq) (*api.RefundOrderResp, error) {
	userId, _ := auth.UserIdFrom(ctx)
	if err := s.orderLogic.RefundOrder(ctx, req.OrderNo, userId); err != nil {
		return nil, err
	}
	return &api.RefundOrderResp{OrderNo: req.OrderNo}, nil
}

// toOrderItem 把订单列表视图条目转换为 HTTP 列表条目，时间格式化为字符串
func toOrderItem(item *aggregate.OrderListItem) *api.OrderItem {
	category := utils.FindFunc(item.Program.Categories, func(c *vo.CategoryBrief) bool {
		return item.Order.TicketCategoryId == c.TicketCategoryId
	})
	return &api.OrderItem{
		OrderNo:          item.Order.OrderNo,
		ProgramId:        item.Order.ProgramId,
		TicketCategoryId: item.Order.TicketCategoryId,
		Status:           int32(item.Order.OrderStatus),
		OrderPrice:       item.Order.OrderPrice,
		CreatedAt:        utils.FormatDateTime(item.Order.CreatedAt),
		Title:            item.Program.Title,
		ImageUrl:         item.Program.ImageUrl,
		City:             item.Program.City,
		Venue:            item.Program.Venue,
		CategoryName:     category.Name,
		TicketCount:      item.Order.TicketCount,
	}
}

// toOrderTicketItem 把座位明细实体转换为 HTTP 条目
func toOrderTicketItem(u *entity.OrderTicket, categoryName string) *api.OrderTicketItem {
	return &api.OrderTicketItem{
		SeatId:           u.SeatId,
		RowNo:            u.RowNo,
		ColNo:            u.ColNo,
		Price:            u.Price,
		TicketCategoryId: u.TicketCategoryId,
		CategoryName:     categoryName,
	}
}
