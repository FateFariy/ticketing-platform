package common

import (
	"context"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
)

// BindHandler 生成「解析请求 DTO → 调用业务接口 → 统一响应」的 handler 工厂。
// 解析失败统一返回参数错误码，业务错误与成功响应都经 Response 收口。
func BindHandler[Req any, Resp any](method func(context.Context, *Req) (*Resp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req Req
		if err := httpx.Parse(r, &req); err != nil {
			Response(w, nil, ErrInvalidParam.Wrap(err))
			return
		}
		resp, err := method(r.Context(), &req)
		Response(w, resp, err)
	}
}

// BindErrHandler 生成无数据体接口的 handler：业务成功时 data 为 null
func BindErrHandler[Req any](method func(context.Context, *Req) error) http.HandlerFunc {
	return BindHandler(func(ctx context.Context, req *Req) (*struct{}, error) {
		return nil, method(ctx, req)
	})
}

// BindNoReqHandler 生成「无请求参数 → 调用业务接口 → 统一响应」的 handler 工厂，
// 用于身份只取上下文、路径与查询参数均无数据的端点
func BindNoReqHandler[Resp any](method func(context.Context) (*Resp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := method(r.Context())
		Response(w, resp, err)
	}
}
