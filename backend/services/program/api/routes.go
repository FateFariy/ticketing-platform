package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 program 服务的公开只读路由，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes(publicRoutes(srv), rest.WithPrefix("/api/v1"))
}

// publicRoutes 公开只读：未登录可浏览检索与详情，不挂鉴权中间件
func publicRoutes(srv HTTPServer) []rest.Route {
	return []rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/programs",
			Handler: SearchProgramsHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/programs/:programId",
			Handler: GetProgramDetailHandler(srv),
		},
		{
			Method:  http.MethodGet,
			Path:    "/programs/:programId/categories/:ticketCategoryId/remain",
			Handler: RemainHandler(srv),
		},
	}
}
