/** 注册请求 */
export interface RegisterReq {
  mobile: string
  name: string
  password: string
}

/** 注册响应 */
export interface RegisterResp {
  userId: string
}

/** 登录请求 */
export interface LoginReq {
  mobile: string
  password: string
}

/** 登录响应 */
export interface LoginResp {
  userId: string
  /** 短效访问令牌，受保护接口凭此携带身份 */
  accessToken: string
  /** 长效刷新令牌，用于访问令牌过期后静默续期 */
  refreshToken: string
}

/** 刷新请求 */
export interface RefreshReq {
  refreshToken: string
}

/** 刷新响应 */
export interface RefreshResp {
  accessToken: string
}

/** 登出请求 */
export interface LogoutReq {
  token: string
}

/** 当前用户账号信息 */
export interface UserProfile {
  userId: string
  name: string
  relName: string
  mobile: string
  /** 性别：1 男 2 女 */
  gender: number
  idNumber: string
  address: string
}

/** 改密请求 */
export interface UpdatePasswordReq {
  oldPassword: string
  newPassword: string
}

/** 购票人条目 */
export interface TicketUserItem {
  id: string
  userId: string
  relName: string
  /** 证件类型：1..6 */
  idType: number
  idNumber: string
}

/** 购票人列表响应 */
export interface ListTicketUserResp {
  list: TicketUserItem[]
}

/** 新增购票人请求 */
export interface AddTicketUserReq {
  relName: string
  /** 证件类型：1..6 */
  idType: number
  idNumber: string
}

/** 新增购票人响应 */
export interface AddTicketUserResp {
  id: string
}

/** 收藏清单响应，按收藏创建时间倒序 */
export interface ListWishlistResp {
  programIds: string[]
}
