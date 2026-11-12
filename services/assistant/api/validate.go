package api

import (
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

const (
	defaultTurnLimit int32 = 20
	maxTurnLimit     int32 = 50
)

// Validate 校验发起对话参数：消息去空白后不能为空
func (r *RunReq) Validate() error {
	if strings.TrimSpace(r.Message) == "" {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验查询单轮参数
func (r *GetRunReq) Validate() error {
	if r.RunId == "" {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验取消单轮参数
func (r *CancelRunReq) Validate() error {
	if r.RunId == "" {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验轮次列表参数并归一 limit 上限，limit 按问答对轮数计
func (r *MessagesReq) Validate() error {
	if r.Limit <= 0 {
		r.Limit = defaultTurnLimit
	}
	if r.Limit > maxTurnLimit {
		r.Limit = maxTurnLimit
	}
	return nil
}
