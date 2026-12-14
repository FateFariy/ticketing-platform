package api

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/pathvar"
)

// RegisterHandlers 注册 program 服务的公开只读路由，公共前缀 /api/v1 由 rest.WithPrefix 统一挂载
func RegisterHandlers(server *rest.Server, srv HTTPServer) {
	routes := []rest.Route{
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
		{
			Method:  http.MethodGet,
			Path:    "/program-types",
			Handler: ListProgramTypesHandler(srv),
		},
	}
	server.AddRoutes(routes, rest.WithPrefix("/api/v1"))
}

var programImageFileNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// RegisterStaticRoutes 注册节目图片静态路由，路径为 /static/programs/:fileName，与业务前缀分离
func RegisterStaticRoutes(server *rest.Server, dir string) {
	fileServer := http.StripPrefix("/static/programs/", http.FileServer(http.Dir(dir)))
	server.AddRoute(rest.Route{
		Method: http.MethodGet,
		Path:   "/static/programs/:fileName",
		Handler: func(w http.ResponseWriter, r *http.Request) {
			fileName := pathvar.Vars(r)["fileName"]
			if !programImageFileNamePattern.MatchString(fileName) || strings.Contains(fileName, "..") {
				http.NotFound(w, r)
				return
			}
			fileServer.ServeHTTP(w, r)
		},
	})
}
