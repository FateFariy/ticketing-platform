package rpc

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/user"
)

type fakeUserClient struct {
	pb.UserClient
	resp *pb.IsFavoriteResp
	err  error
	req  *pb.IsFavoriteReq
}

func (f *fakeUserClient) IsFavorite(_ context.Context, req *pb.IsFavoriteReq,
	_ ...grpc.CallOption) (*pb.IsFavoriteResp, error) {
	f.req = req
	return f.resp, f.err
}

// TestFavoriteClient_IsFavorite 覆盖成功、业务码与传输失败映射
func TestFavoriteClient_IsFavorite(t *testing.T) {
	transportErr := errors.New("连接中断")
	cases := []struct {
		name       string
		resp       *pb.IsFavoriteResp
		err        error
		want       bool
		wantErrIs  error
		wantErrMsg string
	}{
		{name: "已收藏", resp: &pb.IsFavoriteResp{Code: 0, IsFavorite: true}, want: true},
		{name: "未收藏", resp: &pb.IsFavoriteResp{Code: 0, IsFavorite: false}, want: false},
		{
			name:       "业务码原样上抛",
			resp:       &pb.IsFavoriteResp{Code: 1001, Msg: "参数错误"},
			wantErrMsg: "[1001] 参数错误",
		},
		{
			name:      "传输失败映射不可用",
			err:       transportErr,
			wantErrIs: common.ErrUnavailable,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeUserClient{resp: c.resp, err: c.err}
			client := NewFavoriteClient(fake)

			got, err := client.IsFavorite(context.Background(), 5001, 1001)
			if fake.req == nil || fake.req.UserId != 5001 || fake.req.ProgramId != 1001 {
				t.Fatalf("下游请求入参错误: %+v", fake.req)
			}
			if c.wantErrIs != nil {
				if !errors.Is(err, c.wantErrIs) {
					t.Fatalf("期望错误 %v, 实际 %v", c.wantErrIs, err)
				}
				return
			}
			if c.wantErrMsg != "" {
				if err == nil || err.Error() != c.wantErrMsg {
					t.Fatalf("期望错误 %q, 实际 %v", c.wantErrMsg, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("IsFavorite 失败: %v", err)
			}
			if got != c.want {
				t.Errorf("IsFavorite = %v, 期望 %v", got, c.want)
			}
		})
	}
}
