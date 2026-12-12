package api

// RegisterReq 注册请求
type RegisterReq struct {
	Mobile   string `json:"mobile"`   // 手机号
	Name     string `json:"name"`     // 用户昵称
	Password string `json:"password"` // 登录密码
}

// RegisterResp 注册响应
type RegisterResp struct {
	UserId int64 `json:"userId,string"` // 注册生成的用户 ID
}

// LoginReq 登录请求
type LoginReq struct {
	Mobile   string `json:"mobile"`   // 手机号
	Password string `json:"password"` // 登录密码
}

// LoginResp 登录响应
type LoginResp struct {
	UserId       int64  `json:"userId,string"` // 用户 ID
	AccessToken  string `json:"accessToken"`   // 短效 access token
	RefreshToken string `json:"refreshToken"`  // 长效 refresh token
}

// RefreshReq 刷新请求
type RefreshReq struct {
	RefreshToken string `json:"refreshToken"` // 待换发 access token 的 refresh token
}

// RefreshResp 刷新响应
type RefreshResp struct {
	AccessToken string `json:"accessToken"` // 新签发的 access token
}

// LogoutReq 登出请求
type LogoutReq struct {
	Token string `json:"token"` // 待失效的 JWT
}

// GetUserResp 查询用户响应
type GetUserResp struct {
	UserId   int64  `json:"userId,string"` // 用户 ID
	Name     string `json:"name"`          // 用户昵称
	RelName  string `json:"relName"`       // 真实姓名
	Mobile   string `json:"mobile"`        // 手机号
	Gender   int32  `json:"gender"`        // 性别：1 男 2 女
	IdNumber string `json:"idNumber"`      // 身份证号码
	Address  string `json:"address"`       // 收货地址
}

// UpdatePasswordReq 改密请求，用户标识取自身份上下文
type UpdatePasswordReq struct {
	OldPassword string `json:"oldPassword"` // 旧密码
	NewPassword string `json:"newPassword"` // 新密码
}

// AddTicketUserReq 新增购票人请求，购票人归属取自身份上下文
type AddTicketUserReq struct {
	RelName  string `json:"relName"`                    // 真实姓名
	IdType   int32  `json:"idType,options=1|2|3|4|5|6"` // 证件类型：1..6
	IdNumber string `json:"idNumber"`                   // 证件号码
}

// AddTicketUserResp 新增购票人响应
type AddTicketUserResp struct {
	ID int64 `json:"id,string"` // 购票人 ID
}

// TicketUserItem 购票人条目
type TicketUserItem struct {
	ID       int64  `json:"id,string"`     // 购票人 ID
	UserId   int64  `json:"userId,string"` // 所属用户 ID
	RelName  string `json:"relName"`       // 真实姓名
	IdType   int32  `json:"idType"`        // 证件类型：1..6
	IdNumber string `json:"idNumber"`      // 证件号码
}

// ListTicketUserResp 购票人列表响应
type ListTicketUserResp struct {
	List []*TicketUserItem `json:"list"` // 购票人条目列表
}

// DeleteTicketUserReq 删除购票人请求
type DeleteTicketUserReq struct {
	TicketUserId int64 `path:"ticketUserId"` // 待删除的购票人 ID
}

// AddWishlistReq 添加节目收藏请求，用户归属取自身份上下文
type AddWishlistReq struct {
	ProgramId int64 `json:"programId,string"` // 节目 ID
}

// DeleteWishlistReq 取消节目收藏请求，用户归属取自身份上下文
type DeleteWishlistReq struct {
	ProgramId int64 `path:"programId"` // 节目 ID
}

// ListWishlistReq 收藏清单请求：用户归属取自身份上下文，仅 limit 由查询参数指定
type ListWishlistReq struct {
	Limit int `form:"limit,default=20"` // 返回条数，默认取 20、上限 50
}

// ListWishlistResp 收藏清单响应
type ListWishlistResp struct {
	ProgramIds []string `json:"programIds"` // 节目 ID 列表，按收藏创建时间倒序
}
