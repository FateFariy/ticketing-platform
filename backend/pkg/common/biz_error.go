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
	ErrTokenInvalid = NewBizError(1004, "token 无效")
	ErrTokenExpire  = NewBizError(1005, "token 已过期")
	ErrUnavailable  = NewBizError(1006, "服务暂不可用")
	ErrRateLimit    = NewBizError(1007, "请求超出限流阈值")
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

// FromCode 按下游返回的业务码与消息构造错误，用于跨服务业务错误原样上抛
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

// Wrap 以 err 包装为同码业务错误，返回副本避免污染哨兵；err 为 nil 时返回 nil
func (e *BizError) Wrap(err error) *BizError {
	if err == nil {
		return nil
	}
	return &BizError{Code: e.Code, Msg: e.Msg, Err: err}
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
	return NewBizError(code, msg).Wrap(err)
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

// CodeMsg 把任意 error 归一为 (code, msg) 用于响应；
// 内部经 AsBizError 处理，非 *BizError 会被包装为 ErrInternal
func CodeMsg(err error) (int32, string) {
	be := AsBizError(err)
	return int32(be.Code), be.Msg
}
