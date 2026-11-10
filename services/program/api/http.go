// Package api 定义 program 服务的 HTTP 协议层（骨架占位）
package api

import "github.com/zeromicro/go-zero/rest"

// HTTPServer program 服务 HTTP 接入层接口（骨架占位，待补齐业务方法）
type HTTPServer interface{}

// RegisterHandlers 注册 program 服务 HTTP 路由（骨架占位，暂无业务路由）
func RegisterHandlers(server *rest.Server, srv HTTPServer) {}
