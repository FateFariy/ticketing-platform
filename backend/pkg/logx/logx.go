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

// SetWriter 替换全局日志输出器，供测试捕获日志内容
var SetWriter = logx.SetWriter

// NewWriter 基于 io.Writer 构造日志输出器
var NewWriter = logx.NewWriter

// Reset 清空全局日志输出器，恢复默认的控制台输出
var Reset = logx.Reset
