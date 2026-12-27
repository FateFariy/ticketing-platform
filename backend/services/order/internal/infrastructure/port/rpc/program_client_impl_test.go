package rpc

import (
	"context"
	"errors"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/aggregate"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/vo"
)

// fakeProgramServer 合并节目查询与座位操作桩，承载同一个 pb.ProgramServer
type fakeProgramServer struct {
	pb.UnimplementedProgramServer
	detailReq  *pb.GetProgramDetailReq
	detailCode int32
	detail     *pb.ProgramDetail
	lockReq    *pb.LockSeatsReq
	operateReq *pb.OperateSeatsReq
	stateReq   *pb.GetLockResultReq
	stateCode  int32
	state      pb.LockResultState
	stateSeats []*pb.SeatInfo
	lockCode   int32
	listReq    *pb.ListProgramsReq
	listCode   int32
	listResp   []*pb.ProgramSummary
}

func (s *fakeProgramServer) GetProgramDetail(_ context.Context, req *pb.GetProgramDetailReq) (*pb.GetProgramDetailResp, error) {
	s.detailReq = req
	if s.detailCode != 0 {
		return &pb.GetProgramDetailResp{Code: s.detailCode, Msg: "节目不存在"}, nil
	}
	return &pb.GetProgramDetailResp{Code: 0, Msg: "ok", Program: s.detail}, nil
}

func (s *fakeProgramServer) LockSeats(_ context.Context, req *pb.LockSeatsReq) (*pb.LockSeatsResp, error) {
	s.lockReq = req
	if s.lockCode != 0 {
		return &pb.LockSeatsResp{Code: s.lockCode, Msg: "余票不足"}, nil
	}
	return &pb.LockSeatsResp{
		Code: 0, Msg: "ok", TicketCategoryId: 56,
		Seats: []*pb.SeatInfo{{SeatId: 78, RowNo: 2, ColNo: 9, Price: "19.90"}},
	}, nil
}

func (s *fakeProgramServer) OperateSeats(_ context.Context, req *pb.OperateSeatsReq) (*pb.OperateSeatsResp, error) {
	s.operateReq = req
	return &pb.OperateSeatsResp{Code: 0, Msg: "ok"}, nil
}

func (s *fakeProgramServer) GetLockResult(_ context.Context, req *pb.GetLockResultReq) (*pb.GetLockResultResp, error) {
	s.stateReq = req
	if s.stateCode != 0 {
		return &pb.GetLockResultResp{Code: s.stateCode, Msg: "回查失败"}, nil
	}
	return &pb.GetLockResultResp{Code: 0, Msg: "ok", State: s.state,
		Seats: s.stateSeats}, nil
}

func (s *fakeProgramServer) ListPrograms(_ context.Context, req *pb.ListProgramsReq) (*pb.ListProgramsResp, error) {
	s.listReq = req
	if s.listCode != 0 {
		return &pb.ListProgramsResp{Code: s.listCode, Msg: "批量查询失败"}, nil
	}
	return &pb.ListProgramsResp{Code: 0, Msg: "ok", Programs: s.listResp}, nil
}

func newProgramClient(t *testing.T, fake *fakeProgramServer) *ProgramClientImpl {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	pb.RegisterProgramServer(srv, fake)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() { srv.Stop(); _ = lis.Close() })

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("构造 bufconn 连接失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return NewProgramClientFromConn(conn)
}

// TestLimitPerUserSuccess 断言按节目号查询并返回节目限购阈值
func TestLimitPerUserSuccess(t *testing.T) {
	fake := &fakeProgramServer{detail: &pb.ProgramDetail{LimitPerUser: 2}}
	client := newProgramClient(t, fake)
	limit, err := client.LimitPerUser(context.Background(), 34)
	if err != nil {
		t.Fatalf("查询限购阈值失败: %v", err)
	}
	if fake.detailReq.GetProgramId() != 34 {
		t.Errorf("请求节目号 = %d，期望 34", fake.detailReq.GetProgramId())
	}
	if limit != 2 {
		t.Errorf("限购阈值 = %d，期望 2", limit)
	}
}

// TestLimitPerUserProgramNotFound 透传下游「节目不存在」业务错误码
func TestLimitPerUserProgramNotFound(t *testing.T) {
	client := newProgramClient(t, &fakeProgramServer{detailCode: 3001})
	_, err := client.LimitPerUser(context.Background(), 34)
	if code, _ := common.CodeMsg(err); code != 3001 {
		t.Errorf("错误码 = %d，期望 3001，err=%v", code, err)
	}
}

// TestLimitPerUserEmptyDetail 下游返回空详情时视为异常响应
func TestLimitPerUserEmptyDetail(t *testing.T) {
	client := newProgramClient(t, &fakeProgramServer{})
	if _, err := client.LimitPerUser(context.Background(), 34); err == nil {
		t.Fatal("空详情应返回错误")
	}
}

// TestLimitPerUserUnavailable 下游不可用时映射为 1006
func TestLimitPerUserUnavailable(t *testing.T) {
	conn, err := grpc.NewClient("passthrough:///unavailable",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return nil, errors.New("dial failed")
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("构造连接失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	_, err = NewProgramClientFromConn(conn).LimitPerUser(context.Background(), 34)
	if code, _ := common.CodeMsg(err); code != int32(common.ErrUnavailable.Code) {
		t.Errorf("错误码 = %d，期望 %d，err=%v", code, common.ErrUnavailable.Code, err)
	}
}

// TestListPrograms 表驱动覆盖成功映射、业务错误原码上抛、传输错误映射与部分 ID 未命中
func TestListPrograms(t *testing.T) {
	cases := []struct {
		name       string
		fake       *fakeProgramServer
		wantCode   int32
		wantLen    int
		wantTitle  string
		wantErrBiz bool
	}{
		{
			name: "成功映射全部字段",
			fake: &fakeProgramServer{listResp: []*pb.ProgramSummary{{
				ProgramId: 34, Title: "音乐会", Venue: "大剧院", City: "上海", ShowTime: "2026-12-20 19:30",
				ImageUrl: "https://cdn/poster.png",
			}}},
			wantLen: 1, wantTitle: "音乐会",
		},
		{
			name: "部分 ID 未命中只映射返回项",
			fake: &fakeProgramServer{listResp: []*pb.ProgramSummary{
				{ProgramId: 34, Title: "命中节目", ImageUrl: "poster"},
				{ProgramId: 56, Title: "另一节目"},
			}},
			wantLen: 2, wantTitle: "命中节目",
		},
		{
			name: "业务错误原码上抛", fake: &fakeProgramServer{listCode: 3001},
			wantCode: 3001, wantErrBiz: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newProgramClient(t, tc.fake)
			ids := []int64{34, 56}
			briefs, err := client.ListPrograms(context.Background(), ids)
			if tc.wantCode != 0 {
				if code, _ := common.CodeMsg(err); code != tc.wantCode {
					t.Errorf("错误码 = %d，期望 %d，err=%v", code, tc.wantCode, err)
				}
				if briefs != nil {
					t.Errorf("失败时不应返回节目摘要: %+v", briefs)
				}
				return
			}
			if err != nil {
				t.Fatalf("批量查询失败: %v", err)
			}
			if len(briefs) != tc.wantLen {
				t.Fatalf("摘要数 = %d，期望 %d", len(briefs), tc.wantLen)
			}
			if briefs[0].Title != tc.wantTitle {
				t.Errorf("标题 = %q，期望 %q", briefs[0].Title, tc.wantTitle)
			}
			if tc.fake.listReq == nil || len(tc.fake.listReq.GetProgramIds()) != len(ids) {
				t.Fatalf("批量请求未携带全部节目 ID: %+v", tc.fake.listReq)
			}
			for i, id := range ids {
				if tc.fake.listReq.GetProgramIds()[i] != id {
					t.Errorf("第 %d 个节目 ID = %d，期望 %d", i, tc.fake.listReq.GetProgramIds()[i], id)
				}
			}
		})
	}
}

// TestListProgramsFieldMapping 断言 pb 全部展示字段映射到 ProgramBrief，海报空串保持空串
func TestListProgramsFieldMapping(t *testing.T) {
	fake := &fakeProgramServer{listResp: []*pb.ProgramSummary{{
		ProgramId: 34, Title: "音乐会", ImageUrl: "https://cdn/poster.png",
		Venue: "大剧院", City: "上海", ShowTime: "2026-12-20 19:30",
		Categories: []*pb.ProgramCategorySummary{{TicketCategoryId: 10, Name: "看台 B 区"}},
	}, {ProgramId: 56, Title: "无海报节目"}}}
	client := newProgramClient(t, fake)
	briefs, err := client.ListPrograms(context.Background(), []int64{34, 56})
	if err != nil {
		t.Fatalf("批量查询失败: %v", err)
	}
	first := briefs[0]
	if first.ProgramId != 34 || first.Title != "音乐会" || first.ImageUrl != "https://cdn/poster.png" ||
		first.Venue != "大剧院" || first.City != "上海" || first.ShowTime != "2026-12-20 19:30" {
		t.Errorf("字段映射错误: %+v", first)
	}
	if len(first.Categories) != 1 || first.Categories[0].TicketCategoryId != 10 ||
		first.Categories[0].Name != "看台 B 区" {
		t.Errorf("票档摘要映射错误: %+v", first.Categories)
	}
	if briefs[1].ImageUrl != "" || briefs[1].ProgramId != 56 || len(briefs[1].Categories) != 0 {
		t.Errorf("空值字段应保持零值: %+v", briefs[1])
	}
}

// TestListProgramsTransportError 下游不可用时映射为服务不可用错误
func TestListProgramsTransportError(t *testing.T) {
	conn, err := grpc.NewClient("passthrough:///unavailable",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return nil, errors.New("dial failed")
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("构造连接失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	_, err = NewProgramClientFromConn(conn).ListPrograms(context.Background(), []int64{34})
	if code, _ := common.CodeMsg(err); code != int32(common.ErrUnavailable.Code) {
		t.Errorf("错误码 = %d，期望 %d，err=%v", code, common.ErrUnavailable.Code, err)
	}
}

// TestLockSeatsRequestAndMapping 断言请求字段与响应座位映射
func TestLockSeatsRequestAndMapping(t *testing.T) {
	fake := &fakeProgramServer{}
	client := newProgramClient(t, fake)
	sel := &vo.SeatSelection{
		ProgramId: 34, TicketCategoryId: 56, Type: 1, SeatIds: []int64{78},
		Count: 1, Price: common.RequireFromString("19.90"), UserId: 12, OrderNo: 1001,
	}
	seats, err := client.LockSeats(context.Background(), sel)
	if err != nil {
		t.Fatalf("锁座失败: %v", err)
	}
	req := fake.lockReq
	if req.GetProgramId() != 34 || req.GetTicketCategoryId() != 56 || req.GetType() != 1 ||
		req.GetCount() != 1 || req.GetPrice() != "19.90" || req.GetUserId() != 12 ||
		req.GetIdentifier() != "1001" || len(req.GetSeatIds()) != 1 || req.GetSeatIds()[0] != 78 {
		t.Errorf("锁座请求字段错误: %+v", req)
	}
	if len(seats) != 1 {
		t.Fatalf("应返回一个座位，实际 %d", len(seats))
	}
	got := seats[0]
	if got.SeatId != 78 || got.RowNo != 2 || got.ColNo != 9 || got.TicketCategoryId != 56 ||
		!got.Price.Equal(common.RequireFromString("19.90")) {
		t.Errorf("座位映射错误: %+v", got)
	}
}

// TestOperateSeatsStatusMapping 断言释放与确认映射为 status 2/3，并携带座位明细
func TestOperateSeatsStatusMapping(t *testing.T) {
	fake := &fakeProgramServer{}
	client := newProgramClient(t, fake)
	order := &aggregate.OrderDetail{
		Order: &entity.Order{
			OrderNo: 1001, ProgramId: 34, UserId: 12, TicketCategoryId: 56,
			OrderStatus: enum.OrderStatusNoPay,
		},
		Tickets: []*entity.OrderTicket{{SeatId: 78}, {SeatId: 79}},
	}
	ctx := context.Background()
	if err := client.ReleaseSeats(ctx, order); err != nil {
		t.Fatalf("释放座位失败: %v", err)
	}
	if fake.operateReq.GetStatus() != 2 || fake.operateReq.GetOrderNo() != 1001 {
		t.Errorf("释放请求错误: %+v", fake.operateReq)
	}
	if err := client.ConfirmSeats(ctx, order); err != nil {
		t.Fatalf("确认座位失败: %v", err)
	}
	if fake.operateReq.GetStatus() != 3 {
		t.Errorf("确认请求 status 应为 3，实际 %d", fake.operateReq.GetStatus())
	}
	seats := fake.operateReq.GetCategorySeats()
	if len(seats) != 1 || seats[0].GetTicketCategoryId() != 56 ||
		len(seats[0].GetSeatIds()) != 2 || seats[0].GetSeatIds()[0] != 78 {
		t.Errorf("座位集合映射错误: %+v", seats)
	}
}

// TestLockSeatsDownstreamBizError 断言下游业务错误码原样上抛
func TestLockSeatsDownstreamBizError(t *testing.T) {
	client := newProgramClient(t, &fakeProgramServer{lockCode: 3003})
	_, err := client.LockSeats(context.Background(), &vo.SeatSelection{})
	if !errors.Is(err, common.NewBizError(3003, "余票不足")) {
		t.Errorf("应透传 3003，实际 %v", err)
	}
}

// TestGetLockResultLocked 断言 locked 三态、请求字段与回查座位映射
func TestGetLockResultLocked(t *testing.T) {
	fake := &fakeProgramServer{
		state:      pb.LockResultState_LOCK_RESULT_STATE_LOCKED,
		stateSeats: []*pb.SeatInfo{{SeatId: 78, RowNo: 2, ColNo: 9, Price: "19.90"}},
	}
	client := newProgramClient(t, fake)
	state, seats, err := client.GetLockResult(context.Background(), 34, 1001, 56)
	if err != nil {
		t.Fatalf("回查锁座结果失败: %v", err)
	}
	if fake.stateReq.GetProgramId() != 34 || fake.stateReq.GetOrderNo() != 1001 ||
		fake.stateReq.GetTicketCategoryId() != 56 {
		t.Errorf("回查请求字段错误: %+v", fake.stateReq)
	}
	if state != enum.LockResultStateLocked {
		t.Errorf("状态 = %d，期望 locked", state)
	}
	if len(seats) != 1 || seats[0].SeatId != 78 || seats[0].RowNo != 2 || seats[0].ColNo != 9 ||
		seats[0].TicketCategoryId != 56 || !seats[0].Price.Equal(common.RequireFromString("19.90")) {
		t.Errorf("回查座位映射错误: %+v", seats)
	}
}

// TestGetLockResultPendingAndFailed 覆盖 pending 与 failed 三态映射
func TestGetLockResultPendingAndFailed(t *testing.T) {
	cases := []struct {
		name    string
		pbState pb.LockResultState
		want    enum.LockResultState
	}{
		{"pending", pb.LockResultState_LOCK_RESULT_STATE_PENDING, enum.LockResultStatePending},
		{"failed", pb.LockResultState_LOCK_RESULT_STATE_FAILED, enum.LockResultStateFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newProgramClient(t, &fakeProgramServer{state: tc.pbState})
			state, seats, err := client.GetLockResult(context.Background(), 34, 1001, 56)
			if err != nil {
				t.Fatalf("回查失败: %v", err)
			}
			if state != tc.want {
				t.Errorf("状态 = %d，期望 %d", state, tc.want)
			}
			if len(seats) != 0 {
				t.Errorf("非 locked 不应返回座位: %+v", seats)
			}
		})
	}
}

// TestGetLockResultBizError 断言下游业务错误码原样上抛
func TestGetLockResultBizError(t *testing.T) {
	client := newProgramClient(t, &fakeProgramServer{stateCode: 3001})
	if _, _, err := client.GetLockResult(context.Background(), 34, 1001, 56); !errors.Is(err, common.NewBizError(3001, "回查失败")) {
		t.Errorf("应透传 3001，实际 %v", err)
	}
}

// TestGetLockResultUnspecified 下游返回未指定状态时按异常上抛
func TestGetLockResultUnspecified(t *testing.T) {
	client := newProgramClient(t, &fakeProgramServer{})
	if _, _, err := client.GetLockResult(context.Background(), 34, 1001, 56); err == nil {
		t.Fatal("未指定状态应返回错误")
	}
}
