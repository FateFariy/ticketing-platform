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
  /** 用户昵称 */
  name: string
  /** 头像地址 */
  avatarUrl: string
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
  /** 头像地址 */
  avatarUrl: string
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

/** 收藏清单请求，用户归属取自身份上下文 */
export interface ListWishlistReq {
  /** 页码，从 1 起，缺省 1，非正由服务端返回参数错误 */
  page?: number
  /** 每页条数，缺省 20，上限 50，超过上限由服务端按 50 截断 */
  pageSize?: number
}

/** 收藏条目，携带节目摘要与节目状态 */
export interface WishlistItem {
  /** 节目 ID，雪花 ID 以字符串承载，避免 JavaScript 数值精度丢失 */
  programId: string
  /** 节目状态：1 在售 2 已下架 3 已失效 */
  shelfStatus: number
  /** 节目标题 */
  title: string
  /** 节目海报地址 */
  imageUrl: string
  /** 演出城市 */
  city: string
  /** 演出场馆 */
  venue: string
  /** 最近演出时间，UTC+8 字符串 */
  showTime: string
  /** 最低票价，十进制字符串（单位：元） */
  minPrice: string
  /** 节目类型 */
  genres: string[]
}

/** 收藏清单响应，按收藏创建时间倒序，同一时刻按 programId 倒序 */
export interface ListWishlistResp {
  /** 当前页收藏条目 */
  items: WishlistItem[]
  /** 该用户全部收藏条数，不受分页影响 */
  total: number
}
