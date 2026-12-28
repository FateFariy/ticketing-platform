package api

import "github.com/swiftbit/ticketing-platform/pkg/common"

// Validate 校验节目详情请求
func (r *GetProgramDetailReq) Validate() error {
	if r.ProgramId <= 0 {
		return common.ErrInvalidParam
	}
	return nil
}

// Validate 校验票档余量请求
func (r *RemainReq) Validate() error {
	if r.ProgramId <= 0 || r.TicketCategoryId <= 0 {
		return common.ErrInvalidParam
	}
	return nil
}
