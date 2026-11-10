package api

import "errors"

// 本文件为各请求 DTO 实现 go-zero 的 validation.Validator 接口（Validate() error），
// 由 httpx.Parse 在解析请求体后自动调用，使参数校验前置到请求层

// Validate 校验新增购票人请求参数
func (r *AddTicketUserReq) Validate() error {
	if r.UserId <= 0 {
		return errors.New("UserId 必须大于 0")
	}
	if r.RelName == "" {
		return errors.New("relName 不能为空")
	}
	if r.IdNumber == "" {
		return errors.New("IdNumber 不能为空")
	}
	return nil
}

// Validate 校验购票人列表请求参数
func (r *ListTicketUserReq) Validate() error {
	if r.UserId <= 0 {
		return errors.New("UserId 必须大于 0")
	}
	return nil
}

// Validate 校验删除购票人请求参数
func (r *DeleteTicketUserReq) Validate() error {
	if r.TicketUserId <= 0 {
		return errors.New("TicketUserId 必须大于 0")
	}
	return nil
}

// Validate 校验注册请求参数
func (r *RegisterReq) Validate() error {
	if r.Mobile == "" {
		return errors.New("mobile 不能为空")
	}
	if r.Password == "" {
		return errors.New("password 不能为空")
	}
	return nil
}

// Validate 校验登录请求参数
func (r *LoginReq) Validate() error {
	if r.Mobile == "" {
		return errors.New("mobile 不能为空")
	}
	if r.Password == "" {
		return errors.New("password 不能为空")
	}
	return nil
}

// Validate 校验登出请求参数
func (r *LogoutReq) Validate() error {
	if r.Token == "" {
		return errors.New("token 不能为空")
	}
	return nil
}

// Validate 校验查询用户请求参数
func (r *GetUserReq) Validate() error {
	if r.UserId <= 0 {
		return errors.New("UserId 必须大于 0")
	}
	return nil
}

// Validate 校验修改密码请求参数
func (r *UpdatePasswordReq) Validate() error {
	if r.UserId <= 0 {
		return errors.New("UserId 必须大于 0")
	}
	if r.OldPassword == "" {
		return errors.New("oldPassword 不能为空")
	}
	if r.NewPassword == "" {
		return errors.New("newPassword 不能为空")
	}
	return nil
}

// Validate 校验添加收藏请求参数
func (r *AddWishlistReq) Validate() error {
	if r.UserId <= 0 || r.ProgramId <= 0 {
		return errors.New("userId 与 programId 必须大于 0")
	}
	return nil
}

// Validate 校验取消收藏请求参数
func (r *DeleteWishlistReq) Validate() error {
	if r.UserId <= 0 || r.ProgramId <= 0 {
		return errors.New("userId 与 programId 必须大于 0")
	}
	return nil
}

// Validate 校验收藏清单请求参数
func (r *ListWishlistReq) Validate() error {
	if r.UserId <= 0 {
		return errors.New("userId 必须大于 0")
	}
	return nil
}
