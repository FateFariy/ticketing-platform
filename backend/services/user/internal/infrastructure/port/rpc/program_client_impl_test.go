package rpc

import (
	"context"
	"errors"
	"net"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/enum"
)

// fakeProgramServer 节目服务桩：记录批量查询入参，按预设返回业务码或摘要集合
type fakeProgramServer struct {
	pb.UnimplementedProgramServer

	listReq  *pb.ListProgramsReq
	listCode int32
	listResp []*pb.ProgramSummary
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

// TestListProgramBriefsMapping 表驱动断言 listed 到 ShelfStatus 的映射、字段透传与入参顺序
func TestListProgramBriefsMapping(t *testing.T) {
	cases := []struct {
		name   string
		listed int32
		want   enum.ShelfStatus
	}{
		{name: "上架记在售", listed: 1, want: enum.ShelfStatusOnSale},
		{name: "下架记已下架", listed: 0, want: enum.ShelfStatusOffShelf},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeProgramServer{listResp: []*pb.ProgramSummary{{
				ProgramId: 34, Listed: tc.listed, Title: "音乐会", ImageUrl: "https://cdn/poster.png",
				City: "上海", Venue: "大剧院", ShowTime: "2026-12-20 19:30", MinPrice: "19.90",
				Genres: []string{"音乐剧", "话剧"},
			}}}
			client := newProgramClient(t, fake)

			ids := []int64{34, 56}
			items, err := client.ListProgramBriefs(context.Background(), ids)
			if err != nil {
				t.Fatalf("批量取收藏摘要失败: %v", err)
			}
			if len(items) != 1 {
				t.Fatalf("摘要数 = %d，期望 1", len(items))
			}
			got := items[0]
			if got.ProgramId != 34 || got.ShelfStatus != tc.want || got.Title != "音乐会" ||
				got.ImageUrl != "https://cdn/poster.png" || got.City != "上海" || got.Venue != "大剧院" ||
				got.ShowTime != "2026-12-20 19:30" || got.MinPrice != "19.90" ||
				!slices.Equal(got.Genres, []string{"音乐剧", "话剧"}) {
				t.Errorf("摘要映射错误: %+v", got)
			}
			if got := fake.listReq.GetProgramIds(); len(got) != len(ids) || got[0] != 34 || got[1] != 56 {
				t.Errorf("批量请求节目 ID = %v，期望 %v", got, ids)
			}
		})
	}
}

// TestListProgramBriefsBizError 断言下游非 0 业务码原样上抛
func TestListProgramBriefsBizError(t *testing.T) {
	client := newProgramClient(t, &fakeProgramServer{listCode: 3001})
	items, err := client.ListProgramBriefs(context.Background(), []int64{34})
	if items != nil {
		t.Errorf("失败时不应返回摘要: %+v", items)
	}
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) {
		t.Fatalf("期望 *common.BizError，实际 %v", err)
	}
	if bizErr.Code != 3001 || bizErr.Msg != "批量查询失败" {
		t.Errorf("错误码/消息 = %d/%q，期望 3001/批量查询失败", bizErr.Code, bizErr.Msg)
	}
}

// TestListProgramBriefsTransportError 断言传输层失败映射为服务不可用
func TestListProgramBriefsTransportError(t *testing.T) {
	conn, err := grpc.NewClient("passthrough:///unavailable",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return nil, errors.New("dial failed")
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("构造连接失败: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	items, err := NewProgramClientFromConn(conn).ListProgramBriefs(context.Background(), []int64{34})
	if items != nil {
		t.Errorf("失败时不应返回摘要: %+v", items)
	}
	if !errors.Is(err, common.ErrUnavailable) {
		t.Errorf("期望 ErrUnavailable，实际 %v", err)
	}
}
