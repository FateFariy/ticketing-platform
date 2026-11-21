package rpc

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
	programpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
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

// watchTestProgramClient 构造一条上架与一条未上架的节目属性响应
func watchTestProgramClient() *fakeProgramClient {
	unlisted := newTestProgramHit()
	unlisted.ProgramId = 35
	unlisted.Listed = 0
	return &fakeProgramClient{listResp: &programpb.ListProgramsResp{
		Programs: []*programpb.ProgramSummary{newTestProgramHit(), unlisted},
	}}
}

// TestWatchSignalSourceMapping 断言只查已支付订单、去重限条、补齐与未上架剔除
func TestWatchSignalSourceMapping(t *testing.T) {
	order := &fakeOrderClient{resp: &pb.ListOrdersResp{Orders: []*pb.OrderItem{
		{OrderNo: 1001, ProgramId: 34, Status: orderStatusPaid, Price: "19.90"},
		{OrderNo: 1002, ProgramId: 35, Status: orderStatusPaid, Price: "29.90"},
		{OrderNo: 1003, ProgramId: 34, Status: orderStatusPaid, Price: "19.90"},
		{OrderNo: 1004, ProgramId: 36, Status: orderStatusPaid, Price: "39.90"},
	}}}
	programs := watchTestProgramClient()
	source := newWatchSignalSource(order, NewProgramClient(programs), 2)

	signals, err := source.Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("加载观看历史失败: %v", err)
	}
	if order.req.GetUserId() != 12 || order.req.Status == nil || order.req.GetStatus() != orderStatusPaid ||
		order.req.GetPageSize() != watchOrderPageSize || order.req.GetPage() != 1 {
		t.Errorf("观看历史入参错误: %+v", order.req)
	}
	if got := programs.listReq.GetProgramIds(); len(got) != 2 || got[0] != 34 || got[1] != 35 {
		t.Errorf("节目 ID 应去重并按限条截断: %+v", programs.listReq)
	}
	if signals == nil || len(signals.ProgramIds) != 1 || signals.ProgramIds[0] != 34 {
		t.Fatalf("未上架节目应被剔除: %+v", signals)
	}
	if len(signals.Artists) != 2 || signals.Artists[0] != "赖声川" || len(signals.Genres) != 1 {
		t.Errorf("艺人类型补齐错误: %+v", signals)
	}
}

// TestWatchSignalSourceEmptyList 断言无已支付订单时返回可用空信号且不查节目属性
func TestWatchSignalSourceEmptyList(t *testing.T) {
	programs := &fakeProgramClient{}
	signals, err := newWatchSignalSource(&fakeOrderClient{resp: &pb.ListOrdersResp{}},
		NewProgramClient(programs), 50).Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("读取观看历史失败: %v", err)
	}
	if signals == nil || signals.ProgramIds == nil || len(signals.ProgramIds) != 0 {
		t.Errorf("空清单应为非 nil 空切片: %+v", signals)
	}
	if programs.listReq != nil {
		t.Errorf("空清单不应查询节目属性: %+v", programs.listReq)
	}
}

// TestWatchSignalSourceBizError 断言下游业务码原样透传
func TestWatchSignalSourceBizError(t *testing.T) {
	source := newWatchSignalSource(&fakeOrderClient{resp: &pb.ListOrdersResp{Code: 4201, Msg: "查询失败"}},
		NewProgramClient(&fakeProgramClient{}), 50)
	_, err := source.Load(context.Background(), 12)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != 4201 {
		t.Errorf("应透传业务码 4201，实际 %v", err)
	}
}

// TestWatchSignalSourceUnavailable 断言传输错误统一映射为不可用
func TestWatchSignalSourceUnavailable(t *testing.T) {
	source := newWatchSignalSource(&fakeOrderClient{err: status.Error(codes.Unavailable, "连接中断")},
		NewProgramClient(&fakeProgramClient{}), 50)
	_, err := source.Load(context.Background(), 12)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
}

// TestWatchSignalSourceAttributeError 断言属性补齐失败按该路错误上抛
func TestWatchSignalSourceAttributeError(t *testing.T) {
	programs := &fakeProgramClient{listErr: errors.New("节目服务不可用")}
	source := newWatchSignalSource(&fakeOrderClient{resp: &pb.ListOrdersResp{Orders: []*pb.OrderItem{{ProgramId: 34}}}},
		NewProgramClient(programs), 50)
	_, err := source.Load(context.Background(), 12)
	if err == nil || !strings.Contains(err.Error(), "补齐观看历史节目属性") {
		t.Errorf("应返回属性补齐错误，实际 %v", err)
	}
}
