package api

import (
	"context"
	"net/http"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// HTTPServer program 服务 HTTP 接入层接口
type HTTPServer interface {
	// SearchPrograms 多条件检索已上架节目
	SearchPrograms(ctx context.Context, req *SearchProgramsReq) (*SearchProgramsResp, error)

	// GetProgramDetail 查询节目详情
	GetProgramDetail(ctx context.Context, req *GetProgramDetailReq) (*GetProgramDetailResp, error)

	// Remain 查询票档实时余量
	Remain(ctx context.Context, req *RemainReq) (*RemainResp, error)

	// ListProgramTypes 查询节目类型树
	ListProgramTypes(ctx context.Context) (*ListProgramTypesResp, error)
}

// SearchProgramsHandler GET /programs —— 多条件检索已上架节目
func SearchProgramsHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.SearchPrograms)
}

// GetProgramDetailHandler GET /programs/:programId —— 节目详情
func GetProgramDetailHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.GetProgramDetail)
}

// RemainHandler GET /programs/:programId/categories/:ticketCategoryId/remain —— 票档实时余量
func RemainHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindHandler(srv.Remain)
}

// ListProgramTypesHandler GET /program-types —— 节目类型树
func ListProgramTypesHandler(srv HTTPServer) http.HandlerFunc {
	return common.BindNoReqHandler(srv.ListProgramTypes)
}
