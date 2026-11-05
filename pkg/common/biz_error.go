// Package common 定义全仓共享的业务错误、统一响应、分页模型与通用选项
package common

import (
	"errors"
	"fmt"
)

// 1001~1099 通用错误段：所有服务共享，不得重复定义
var (
	ErrInvalidParam = NewBizError(1001, "参数错误")
	ErrInternal     = NewBizError(1002, "服务内部错误")
	ErrConcurrent   = NewBizError(1003, "操作过于频繁")
	ErrRateLimit    = NewBizError(1004, "请求超出限流阈值")
	ErrUnavailable  = NewBizError(1006, "服务暂不可用")
)

// BizError 带错误码的业务错误：Code 由服务分段，Msg 为用户可读描述，
// Err 可选地包装底层错误，用于 fmt.Errorf("%w") 错误链保留
type BizError struct {
	Code int    // 业务错误码
	Msg  string // 业务错误描述
	Err  error  // 原始底层错误（用于错误链）
}

// NewBizError 创建业务错误
func NewBizError(code int, msg string) *BizError {
	return &BizError{Code: code, Msg: msg}
}

// NewBizErrorf 格式化创建业务错误
func NewBizErrorf(code int, format string, args ...any) *BizError {
	return &BizError{Code: code, Msg: fmt.Sprintf(format, args...)}
}

// FromCode 将跨服务透传的 (code, msg) 还原为 BizError
// 用在 gRPC 调用方把下游 Resp{Code, Msg} 转回业务错误时
func FromCode(code int, msg string) *BizError {
	return &BizError{Code: code, Msg: msg}
}

// Error 实现 error 接口
func (e *BizError) Error() string { return fmt.Sprintf("[%d] %s", e.Code, e.Msg) }

// Unwrap 获取原始底层错误
func (e *BizError) Unwrap() error { return e.Err }

// Format 以 args 填充 Msg 中的占位符，返回新实例，返回副本而非原地改写，避免并发请求互相覆盖哨兵的错误信息
func (e *BizError) Format(args ...any) *BizError {
	return &BizError{
		Code: e.Code,
		Msg:  fmt.Sprintf(e.Msg, args...),
		Err:  e.Err,
	}
}

// Is 按错误码判等，使 errors.Is 能比较 Format 产出的副本与哨兵
func (e *BizError) Is(target error) bool {
	if e == nil {
		return false
	}
	if e == target {
		return true
	}
	var bizErr *BizError
	if errors.As(target, &bizErr) {
		return bizErr.Code == e.Code
	}
	return false
}

// WrapErr 将底层原始错误包装为带业务码的错误；err 为 nil 时返回 nil
func WrapErr(code int, msg string, err error) *BizError {
	if err == nil {
		return nil
	}
	return &BizError{Code: code, Msg: msg, Err: err}
}

// AsBizError 把任意 error 尝试转为 *BizError；失败时返回带 ErrInternal 码的封装
func AsBizError(err error) *BizError {
	if err == nil {
		return nil
	}
	var be *BizError
	if errors.As(err, &be) {
		return be
	}
	return WrapErr(ErrInternal.Code, "服务内部错误："+err.Error(), err)
}
