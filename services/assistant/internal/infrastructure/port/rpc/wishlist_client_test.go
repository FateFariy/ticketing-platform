package rpc

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
)

// fakeUserClient 手写的 user 客户端替身
type fakeUserClient struct {
	req  *pb.ListWishlistReq
	resp *pb.ListWishlistResp
	err  error
}

var _ pb.UserClient = (*fakeUserClient)(nil)

func (f *fakeUserClient) VerifyTicketUser(context.Context, *pb.VerifyTicketUserReq, ...grpc.CallOption) (*pb.VerifyTicketUserResp, error) {
	return nil, nil
}

func (f *fakeUserClient) ListWishlist(_ context.Context, in *pb.ListWishlistReq, _ ...grpc.CallOption) (*pb.ListWishlistResp, error) {
	f.req = in
	return f.resp, f.err
}

// TestWishlistClientMapping 断言用户 ID 转换、限量透传与节目 ID 映射
func TestWishlistClientMapping(t *testing.T) {
	fake := &fakeUserClient{resp: &pb.ListWishlistResp{ProgramIds: []int64{34, 35}}}
	signals, err := NewWishlistClient(fake).ListWishlist(context.Background(), 12, 50)
	if err != nil {
		t.Fatalf("读取收藏清单失败: %v", err)
	}
	if fake.req.GetUserId() != 12 || fake.req.GetLimit() != 50 {
		t.Errorf("收藏清单入参错误: %+v", fake.req)
	}
	if signals == nil || len(signals.ProgramIds) != 2 || signals.ProgramIds[0] != 34 || signals.ProgramIds[1] != 35 {
		t.Errorf("收藏清单映射错误: %+v", signals)
	}
}

// TestWishlistClientEmptyList 断言空清单返回可用信号且不含节目
func TestWishlistClientEmptyList(t *testing.T) {
	signals, err := NewWishlistClient(&fakeUserClient{resp: &pb.ListWishlistResp{}}).
		ListWishlist(context.Background(), 12, 50)
	if err != nil {
		t.Fatalf("读取收藏清单失败: %v", err)
	}
	if signals == nil {
		t.Fatal("空清单应返回非 nil 信号")
	}
	if len(signals.ProgramIds) != 0 {
		t.Errorf("空清单应无节目，实际 %+v", signals.ProgramIds)
	}
}

// TestWishlistClientBizError 断言下游业务码原样透传
func TestWishlistClientBizError(t *testing.T) {
	_, err := NewWishlistClient(&fakeUserClient{resp: &pb.ListWishlistResp{Code: 4101, Msg: "用户不存在"}}).
		ListWishlist(context.Background(), 12, 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != 4101 {
		t.Errorf("应透传业务码 4101，实际 %v", err)
	}
}

// TestWishlistClientUnimplemented 断言未实现也映射为不可用，由 SignalLoader 降级
func TestWishlistClientUnimplemented(t *testing.T) {
	_, err := NewWishlistClient(&fakeUserClient{err: status.Error(codes.Unimplemented, "未实现")}).
		ListWishlist(context.Background(), 12, 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("未实现应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
}

// TestWishlistClientTransportError 断言其他传输错误映射为不可用
func TestWishlistClientTransportError(t *testing.T) {
	_, err := NewWishlistClient(&fakeUserClient{err: status.Error(codes.Internal, "连接中断")}).
		ListWishlist(context.Background(), 12, 50)
	var bizErr *common.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != common.ErrUnavailable.Code {
		t.Errorf("应映射为 %d，实际 %v", common.ErrUnavailable.Code, err)
	}
}
