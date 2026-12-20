package api

import (
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

const (
	defaultTurnLimit       int32 = 20
	maxTurnLimit           int32 = 50
	defaultPreferenceLimit int32 = 10
	maxPreferenceLimit     int32 = 50
	maxDeletePreferenceIds int32 = 50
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

// Validate 校验偏好列表参数并归一 limit：默认 10，超过 50 按 50 截断
func (r *PreferencesReq) Validate() error {
	if r.Limit <= 0 {
		r.Limit = defaultPreferenceLimit
	}
	if r.Limit > maxPreferenceLimit {
		r.Limit = maxPreferenceLimit
	}
	return nil
}

// Validate 校验按 ID 批量删除偏好参数：数组非空、不超过 50
func (r *DeletePreferencesReq) Validate() error {
	if len(r.PreferenceIds) == 0 {
		return common.ErrInvalidParam
	}
	if len(r.PreferenceIds) > int(maxDeletePreferenceIds) {
		return common.ErrInvalidParam
	}
	return nil
}
