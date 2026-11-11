package api

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

// RegisterHandlers 注册 program 服务的三条只读路由，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	server.AddRoutes([]rest.Route{
		{
			Method:  http.MethodPost,
			Path:    "/programs",
			Handler: SearchProgramsHandler(srv)},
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
	}, rest.WithPrefix("/api/v1"))
}
