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
	programpb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
)

// fakeUserClient 手写的 user 客户端替身
type fakeUserClient struct {
	req  *pb.ListFavoriteReq
	resp *pb.ListFavoriteResp
	err  error
}

var _ pb.UserClient = (*fakeUserClient)(nil)

func (f *fakeUserClient) VerifyTicketUser(context.Context, *pb.VerifyTicketUserReq, ...grpc.CallOption) (*pb.VerifyTicketUserResp, error) {
	return nil, nil
}

func (f *fakeUserClient) ListFavorite(_ context.Context, in *pb.ListFavoriteReq, _ ...grpc.CallOption) (*pb.ListFavoriteResp, error) {
	f.req = in
	return f.resp, f.err
}

func (f *fakeUserClient) IsFavorite(context.Context, *pb.IsFavoriteReq, ...grpc.CallOption) (*pb.IsFavoriteResp, error) {
	return nil, nil
}

// favoriteTestProgramClient 构造一条上架与一条未上架的节目属性响应
func favoriteTestProgramClient() *fakeProgramClient {
	unlisted := newTestProgramHit()
	unlisted.ProgramId = 35
	unlisted.Listed = 0
	return &fakeProgramClient{listResp: &programpb.ListProgramsResp{
		Programs: []*programpb.ProgramSummary{newTestProgramHit(), unlisted},
	}}
}

// TestFavoriteSignalSourceMapping 断言首屏条数入参、节目 ID 去重、属性补齐与未上架剔除
func TestFavoriteSignalSourceMapping(t *testing.T) {
	user := &fakeUserClient{resp: &pb.ListFavoriteResp{ProgramIds: []int64{34, 35, 34, 36}}}
	programs := favoriteTestProgramClient()
	source := newFavoriteSignalSource(user, NewProgramClient(programs), 2)

	signals, err := source.Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("加载收藏信号失败: %v", err)
	}
	if user.req.GetUserId() != 12 || user.req.GetLimit() != 2 {
		t.Errorf("收藏清单入参错误: %+v", user.req)
	}
	// limit 只作为查询参数下传，去重在本服务完成但不截断，假客户端返回的 36 也应进入补齐
	if got := programs.listReq.GetProgramIds(); len(got) != 3 || got[0] != 34 || got[1] != 35 || got[2] != 36 {
		t.Errorf("节目 ID 应去重: %+v", programs.listReq)
	}
	if signals == nil || len(signals.ProgramIds) != 1 || signals.ProgramIds[0] != 34 {
		t.Fatalf("未上架节目应被剔除: %+v", signals)
	}
	if len(signals.Artists) != 2 || signals.Artists[0] != "赖声川" || len(signals.Genres) != 1 {
		t.Errorf("艺人类型补齐错误: %+v", signals)
	}
}

// TestFavoriteSignalSourceEmptyList 断言空清单直接返回可用空信号且不查节目属性
func TestFavoriteSignalSourceEmptyList(t *testing.T) {
	programs := &fakeProgramClient{}
	signals, err := newFavoriteSignalSource(&fakeUserClient{resp: &pb.ListFavoriteResp{}},
		NewProgramClient(programs), 50).Load(context.Background(), 12)
	if err != nil {
		t.Fatalf("读取收藏清单失败: %v", err)
	}
	if signals == nil || signals.ProgramIds == nil || len(signals.ProgramIds) != 0 {
		t.Errorf("空清单应为非 nil 空切片: %+v", signals)
	}
	if programs.listReq != nil {
		t.Errorf("空清单不应查询节目属性: %+v", programs.listReq)
	}
}

// TestFavoriteSignalSourceBizError 断言下游业务码原样透传
func TestFavoriteSignalSourceBizError(t *testing.T) {
	source := newFavoriteSignalSource(&fakeUserClient{resp: &pb.ListFavoriteResp{Code: 4101, Msg: "用户不存在"}},
		NewProgramClient(&fakeProgramClient{}), 50)
	_, err := source.Load(context.Background(), 12)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != 4101 {
		t.Errorf("应透传业务码 4101，实际 %v", err)
	}
}

// TestFavoriteSignalSourceUnavailable 断言未实现与传输错误统一映射为不可用
func TestFavoriteSignalSourceUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "未实现", err: status.Error(codes.Unimplemented, "未实现")},
		{name: "传输错误", err: status.Error(codes.Internal, "连接中断")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := newFavoriteSignalSource(&fakeUserClient{err: tc.err},
				NewProgramClient(&fakeProgramClient{}), 50)
			_, err := source.Load(context.Background(), 12)
			var bizErr *common.BizError
			if !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
				t.Errorf("应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
			}
		})
	}
}

// TestFavoriteSignalSourceAttributeError 断言属性补齐失败按该路错误上抛
func TestFavoriteSignalSourceAttributeError(t *testing.T) {
	programs := &fakeProgramClient{listErr: errors.New("节目服务不可用")}
	source := newFavoriteSignalSource(&fakeUserClient{resp: &pb.ListFavoriteResp{ProgramIds: []int64{34}}},
		NewProgramClient(programs), 50)
	_, err := source.Load(context.Background(), 12)
	if err == nil || !strings.Contains(err.Error(), "补齐收藏节目属性") {
		t.Errorf("应返回属性补齐错误，实际 %v", err)
	}
}
