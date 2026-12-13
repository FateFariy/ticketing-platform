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
	Name         string `json:"name"`          // 用户昵称
	AvatarUrl    string `json:"avatarUrl"`     // 头像地址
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
	UserId    int64  `json:"userId,string"` // 用户 ID
	Name      string `json:"name"`          // 用户昵称
	RelName   string `json:"relName"`       // 真实姓名
	Mobile    string `json:"mobile"`        // 手机号
	Gender    int32  `json:"gender"`        // 性别：1 男 2 女
	IdNumber  string `json:"idNumber"`      // 身份证号码
	Address   string `json:"address"`       // 收货地址
	AvatarUrl string `json:"avatarUrl"`     // 头像地址
}

// UpdatePasswordReq 改密请求
type UpdatePasswordReq struct {
	OldPassword string `json:"oldPassword"` // 旧密码
	NewPassword string `json:"newPassword"` // 新密码
}

// AddTicketUserReq 新增购票人请求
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

// AddWishlistReq 添加节目收藏请求
type AddWishlistReq struct {
	ProgramId int64 `json:"programId,string"` // 节目 ID
}

// DeleteWishlistReq 取消节目收藏请求
type DeleteWishlistReq struct {
	ProgramId int64 `path:"programId"` // 节目 ID
}

// ListWishlistReq 收藏清单请求：分页由查询参数指定
type ListWishlistReq struct {
	Page     int `form:"page,default=1"`      // 页码，从 1 开始，默认 1
	PageSize int `form:"pageSize,default=20"` // 每页条数，默认 20，上限 50
}

// WishlistItem 收藏条目：节目摘要由服务端补齐
type WishlistItem struct {
	ProgramId   int64    `json:"programId,string"` // 节目 ID
	ShelfStatus int32    `json:"shelfStatus"`      // 节目状态：1 在售 2 已下架 3 已失效
	Title       string   `json:"title"`            // 节目标题
	ImageUrl    string   `json:"imageUrl"`         // 节目海报地址
	City        string   `json:"city"`             // 城市
	Venue       string   `json:"venue"`            // 场馆
	ShowTime    string   `json:"showTime"`         // 最近一场演出时间（UTC+8 字符串）
	MinPrice    string   `json:"minPrice"`         // 最低价（元，十进制字符串）
	Genres      []string `json:"genres"`           // 节目类型
}

// ListWishlistResp 收藏清单响应，空列表返回 []
type ListWishlistResp struct {
	Items []*WishlistItem `json:"items"` // 收藏条目，按收藏创建时间倒序
	Total int64           `json:"total"` // 该用户全部收藏数
}
