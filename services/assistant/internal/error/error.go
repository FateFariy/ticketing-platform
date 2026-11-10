// Package error 定义 assistant 服务的业务错误哨兵
package error

import "github.com/swiftbit/ticketing-platform/pkg/common"

var (
	ErrConversationBusy  = common.NewBizError(7001, "对话已有进行中的请求")
	ErrIdentityRequired  = common.NewBizError(7002, "未解析出用户身份")
	ErrRunNotFound       = common.NewBizError(7003, "轮次不存在或不属于当前用户")
	ErrStreamUnsupported = common.NewBizError(7004, "响应流不支持推送")
	ErrRunTerminal       = common.NewBizError(7005, "轮次已结束")
	ErrRunTransition     = common.NewBizError(7006, "非法状态流转：%s -> %s")
	ErrSlotRequired      = common.NewBizError(7007, "删除偏好时 slot 不能为空")
)
