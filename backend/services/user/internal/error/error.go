package error

import "github.com/swiftbit/ticketing-platform/pkg/common"

var (
	ErrUserNotFound       = common.NewBizError(2001, "用户不存在")
	ErrUserDisabled       = common.NewBizError(2002, "用户已禁用")
	ErrUserPwdInvalid     = common.NewBizError(2003, "密码错误")
	ErrUserExist          = common.NewBizError(2004, "用户已存在")
	ErrMobileOrPwdInvalid = common.NewBizError(2005, "手机号或密码错误")
	ErrLoginErrorTooMany  = common.NewBizError(2006, "错误次数过多，请稍后重试")
	ErrTokenInvalid       = common.NewBizError(2007, "token 无效")
	ErrTokenExpire        = common.NewBizError(2008, "token 已过期")
	ErrTicketUserNotFound = common.NewBizError(2009, "购票人不存在")
)
