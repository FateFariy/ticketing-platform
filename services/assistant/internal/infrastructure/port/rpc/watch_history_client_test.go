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

// fakeOrderClient 手写的 order 客户端替身
type fakeOrderClient struct {
	req  *pb.ListWatchedProgramsReq
	resp *pb.ListWatchedProgramsResp
	err  error
}

var _ pb.OrderClient = (*fakeOrderClient)(nil)

func (f *fakeOrderClient) CreateOrder(context.Context, *pb.CreateOrderReq, ...grpc.CallOption) (*pb.CreateOrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) PayOrder(context.Context, *pb.PayOrderReq, ...grpc.CallOption) (*pb.PayOrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) CancelOrder(context.Context, *pb.OrderIdentityReq, ...grpc.CallOption) (*pb.OrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) PayNotify(context.Context, *pb.OrderIdentityReq, ...grpc.CallOption) (*pb.OrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) GetOrder(context.Context, *pb.OrderIdentityReq, ...grpc.CallOption) (*pb.OrderResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) ListOrders(context.Context, *pb.ListOrdersReq, ...grpc.CallOption) (*pb.ListOrdersResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) GetOrderStatus(context.Context, *pb.GetOrderStatusReq, ...grpc.CallOption) (*pb.GetOrderStatusResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) ListUnhandledRecords(context.Context, *pb.ListUnhandledRecordsReq, ...grpc.CallOption) (*pb.ListUnhandledRecordsResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) MarkRecordsReconciled(context.Context, *pb.MarkRecordsReconciledReq, ...grpc.CallOption) (*pb.MarkRecordsReconciledResp, error) {
	return nil, nil
}

func (f *fakeOrderClient) ListWatchedPrograms(_ context.Context, in *pb.ListWatchedProgramsReq, _ ...grpc.CallOption) (*pb.ListWatchedProgramsResp, error) {
	f.req = in
	return f.resp, f.err
}

// TestWatchHistoryClientMapping 断言只消费节目 ID，丢弃订单侧标题与观看时间
func TestWatchHistoryClientMapping(t *testing.T) {
	fake := &fakeOrderClient{resp: &pb.ListWatchedProgramsResp{Programs: []*pb.WatchedProgramItem{
		{ProgramId: 34, ProgramTitle: "订单侧快照标题", WatchedAt: "2026-05-01 10:00:00"},
		{ProgramId: 35, ProgramTitle: "另一标题", WatchedAt: "2026-05-02 10:00:00"},
	}}}
	signals, err := NewWatchHistoryClient(fake).ListWatchedPrograms(context.Background(), "12", 50)
	if err != nil {
		t.Fatalf("读取观看历史失败: %v", err)
	}
	if fake.req.GetUserId() != 12 || fake.req.GetLimit() != 50 {
		t.Errorf("观看历史入参错误: %+v", fake.req)
	}
	if signals == nil || len(signals.ProgramIds) != 2 || signals.ProgramIds[0] != 34 || signals.ProgramIds[1] != 35 {
		t.Errorf("观看历史应只保留节目 ID，实际 %+v", signals)
	}
}

// TestWatchHistoryClientEmptyList 断言空清单返回非 nil 的可用信号
func TestWatchHistoryClientEmptyList(t *testing.T) {
	signals, err := NewWatchHistoryClient(&fakeOrderClient{resp: &pb.ListWatchedProgramsResp{}}).
		ListWatchedPrograms(context.Background(), "12", 50)
	if err != nil {
		t.Fatalf("读取观看历史失败: %v", err)
	}
	if signals == nil || signals.ProgramIds == nil || len(signals.ProgramIds) != 0 {
		t.Errorf("空清单应为非 nil 空切片，实际 %+v", signals)
	}
}

// TestWatchHistoryClientInvalidUserId 断言非法用户 ID 返回参数错误
func TestWatchHistoryClientInvalidUserId(t *testing.T) {
	_, err := NewWatchHistoryClient(&fakeOrderClient{}).ListWatchedPrograms(context.Background(), "", 50)
	if !errors.Is(err, common.ErrInvalidParam) {
		t.Errorf("应返回参数错误，实际 %v", err)
	}
}

// TestWatchHistoryClientBizError 断言下游业务码原样透传
func TestWatchHistoryClientBizError(t *testing.T) {
	_, err := NewWatchHistoryClient(&fakeOrderClient{resp: &pb.ListWatchedProgramsResp{Code: 4201, Msg: "查询失败"}}).
		ListWatchedPrograms(context.Background(), "12", 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != 4201 {
		t.Errorf("应透传业务码 4201，实际 %v", err)
	}
}

// TestWatchHistoryClientUnimplemented 断言未实现时归为信号不可用
func TestWatchHistoryClientUnimplemented(t *testing.T) {
	signals, err := NewWatchHistoryClient(&fakeOrderClient{err: status.Error(codes.Unimplemented, "未实现")}).
		ListWatchedPrograms(context.Background(), "12", 50)
	if err != nil || signals != nil {
		t.Errorf("未实现应返回 (nil, nil)，实际 (%+v, %v)", signals, err)
	}
}

// TestWatchHistoryClientTransportError 断言其他传输错误映射为不可用
func TestWatchHistoryClientTransportError(t *testing.T) {
	_, err := NewWatchHistoryClient(&fakeOrderClient{err: status.Error(codes.Unavailable, "连接中断")}).
		ListWatchedPrograms(context.Background(), "12", 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
}
