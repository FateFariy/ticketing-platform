package logic

import (
	"context"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// TestOrderLifecycle 用 fake 库存端口串起创建、详情、支付、取消与回调，不依赖真实 program
func TestOrderLifecycle(t *testing.T) {
	d := newTestLogic(t)
	ctx := context.Background()

	// 订单 A：创建 → 详情 → 发起支付(状态不变) → 回调 → 重复回调幂等 → 详情为已支付
	cmdA := sampleCmd()
	orderA, err := d.createOrder(ctx, cmdA)
	if err != nil {
		t.Fatalf("创建订单 A 失败: %v", err)
	}
	detailA, err := d.logic.GetOrder(ctx, orderA.Order.OrderNo, cmdA.UserId)
	if err != nil {
		t.Fatalf("查询订单 A 失败: %v", err)
	}
	if len(detailA.Tickets) != 1 || detailA.Order.OrderStatus != enum.OrderStatusNoPay {
		t.Errorf("订单 A 初始状态或明细错误: %+v", detailA)
	}
	if _, err := d.logic.PayOrder(ctx, orderA.Order.OrderNo, cmdA.UserId, "mock"); err != nil {
		t.Fatalf("发起支付订单 A 失败: %v", err)
	}
	if err := d.logic.PayNotify(ctx, orderA.Order.OrderNo); err != nil {
		t.Fatalf("支付回调订单 A 失败: %v", err)
	}
	if err := d.logic.PayNotify(ctx, orderA.Order.OrderNo); err != nil {
		t.Fatalf("重复回调订单 A 应幂等成功: %v", err)
	}
	detailA, err = d.logic.GetOrder(ctx, orderA.Order.OrderNo, cmdA.UserId)
	if err != nil || detailA.Order.OrderStatus != enum.OrderStatusPayed {
		t.Errorf("订单 A 应停留在已支付: detail=%+v err=%v", detailA, err)
	}

	// 订单 B：不同票档视为不同请求；创建 → 详情 → 取消 → 迟到回调 → 详情为已退款
	cmdB := sampleCmd()
	cmdB.TicketCategoryId = 57
	orderB, err := d.createOrder(ctx, cmdB)
	if err != nil {
		t.Fatalf("创建订单 B 失败: %v", err)
	}
	if orderB.Order.OrderNo == orderA.Order.OrderNo {
		t.Fatal("不同请求不应复用订单号")
	}
	if _, err := d.logic.GetOrder(ctx, orderB.Order.OrderNo, cmdB.UserId); err != nil {
		t.Fatalf("查询订单 B 失败: %v", err)
	}
	if _, err := d.logic.PayOrder(ctx, orderB.Order.OrderNo, cmdB.UserId, "mock"); err != nil {
		t.Fatalf("订单 B 发起支付失败: %v", err)
	}
	if err := d.logic.CancelOrder(ctx, orderB.Order.OrderNo); err != nil {
		t.Fatalf("取消订单 B 失败: %v", err)
	}
	if err := d.logic.CancelOrder(ctx, orderB.Order.OrderNo); err != nil {
		t.Fatalf("重复取消订单 B 应幂等成功: %v", err)
	}
	if err := d.logic.PayNotify(ctx, orderB.Order.OrderNo); err != nil {
		t.Fatalf("迟到回调失败: %v", err)
	}
	detailB, err := d.logic.GetOrder(ctx, orderB.Order.OrderNo, cmdB.UserId)
	if err != nil || detailB.Order.OrderStatus != enum.OrderStatusRefunded {
		t.Errorf("订单 B 应流转为已退款: detail=%+v err=%v", detailB, err)
	}

	// 全链路只锁座两次、落库两单，延迟取消消息随下单事务各写一条
	if d.inventory.lockCalls != 2 || countOutboxType(d, enum.MsgTypeDelayCancel) != 2 || len(d.repo.orders) != 2 {
		t.Errorf("链路副作用次数错误: lock=%d delay=%d orders=%d",
			d.inventory.lockCalls, countOutboxType(d, enum.MsgTypeDelayCancel), len(d.repo.orders))
	}
}
