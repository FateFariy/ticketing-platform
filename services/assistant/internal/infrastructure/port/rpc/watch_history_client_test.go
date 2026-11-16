package rpc

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
)

// fakeOrderClient 手写的 order 客户端替身，记录 ListOrders 入参
type fakeOrderClient struct {
	req  *pb.ListOrdersReq
	resp *pb.ListOrdersResp
	err  error
}

var _ pb.OrderClient = (*fakeOrderClient)(nil)

func (f *fakeOrderClient) CancelOrder(context.Context, *pb.OrderIdentityReq, ...grpc.CallOption) (*pb.OrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) PayNotify(context.Context, *pb.OrderIdentityReq, ...grpc.CallOption) (*pb.OrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) GetOrder(context.Context, *pb.OrderIdentityReq, ...grpc.CallOption) (*pb.OrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) ListOrders(_ context.Context, in *pb.ListOrdersReq, _ ...grpc.CallOption) (*pb.ListOrdersResp, error) {
	f.req = in
	return f.resp, f.err
}

func (f *fakeOrderClient) GetOrderStatus(context.Context, *pb.GetOrderStatusReq, ...grpc.CallOption) (*pb.GetOrderStatusResp, error) {
	return nil, nil
}

// TestWatchHistoryClientMapping 断言只查已支付订单、固定首页 50 条，且只消费节目 ID
func TestWatchHistoryClientMapping(t *testing.T) {
	fake := &fakeOrderClient{resp: &pb.ListOrdersResp{Orders: []*pb.OrderItem{
		{OrderNo: 1001, ProgramId: 34, Status: orderStatusPaid, Price: "19.90"},
		{OrderNo: 1002, ProgramId: 35, Status: orderStatusPaid, Price: "29.90"},
	}}}
	signals, err := NewWatchHistoryClient(fake).ListWatchedPrograms(context.Background(), 12, 50)
	if err != nil {
		t.Fatalf("读取观看历史失败: %v", err)
	}
	if fake.req.GetUserId() != 12 || fake.req.Status == nil || fake.req.GetStatus() != orderStatusPaid ||
		fake.req.GetPageSize() != watchOrderPageSize || fake.req.GetPage() != 1 {
		t.Errorf("观看历史入参错误: %+v", fake.req)
	}
	if signals == nil || len(signals.ProgramIds) != 2 || signals.ProgramIds[0] != 34 || signals.ProgramIds[1] != 35 {
		t.Errorf("观看历史应只保留节目 ID，实际 %+v", signals)
	}
}

// TestWatchHistoryClientDedupAndLimit 断言多单同一节目去重，并按 limit 截断
func TestWatchHistoryClientDedupAndLimit(t *testing.T) {
	fake := &fakeOrderClient{resp: &pb.ListOrdersResp{Orders: []*pb.OrderItem{
		{ProgramId: 34},
		{ProgramId: 34},
		{ProgramId: 35},
		{ProgramId: 36},
	}}}
	signals, err := NewWatchHistoryClient(fake).ListWatchedPrograms(context.Background(), 12, 2)
	if err != nil {
		t.Fatalf("读取观看历史失败: %v", err)
	}
	if signals == nil || len(signals.ProgramIds) != 2 || signals.ProgramIds[0] != 34 || signals.ProgramIds[1] != 35 {
		t.Errorf("去重截断后应为 [34 35]，实际 %+v", signals)
	}
}

// TestWatchHistoryClientEmptyList 断言空清单返回非 nil 的可用信号
func TestWatchHistoryClientEmptyList(t *testing.T) {
	signals, err := NewWatchHistoryClient(&fakeOrderClient{resp: &pb.ListOrdersResp{}}).
		ListWatchedPrograms(context.Background(), 12, 50)
	if err != nil {
		t.Fatalf("读取观看历史失败: %v", err)
	}
	if signals == nil || signals.ProgramIds == nil || len(signals.ProgramIds) != 0 {
		t.Errorf("空清单应为非 nil 空切片，实际 %+v", signals)
	}
}

// TestWatchHistoryClientBizError 断言下游业务码原样透传
func TestWatchHistoryClientBizError(t *testing.T) {
	_, err := NewWatchHistoryClient(&fakeOrderClient{resp: &pb.ListOrdersResp{Code: 4201, Msg: "查询失败"}}).
		ListWatchedPrograms(context.Background(), 12, 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != 4201 {
		t.Errorf("应透传业务码 4201，实际 %v", err)
	}
}

// TestWatchHistoryClientTransportError 断言传输错误映射为不可用
func TestWatchHistoryClientTransportError(t *testing.T) {
	_, err := NewWatchHistoryClient(&fakeOrderClient{err: status.Error(codes.Unavailable, "连接中断")}).
		ListWatchedPrograms(context.Background(), 12, 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
}
