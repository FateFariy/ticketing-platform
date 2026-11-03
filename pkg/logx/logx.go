package logx

import "github.com/zeromicro/go-zero/core/logx"

var (
	Info   = logx.Info
	Infof  = logx.Infof
	Error  = logx.Error
	Errorf = logx.Errorf
	Warn   = logx.Severef
	Warnf  = logx.Severef
)

// WithContext 从 ctx 取 logx.Entry，供 HTTP Handler / gRPC 方法写请求级日志
var WithContext = logx.WithContext
