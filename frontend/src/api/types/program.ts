/** 场次条目 */
export interface ShowTimeItem {
  showTimeId: string
  /** UTC+8 时间字符串 */
  showTime: string
}

/** 票档条目 */
export interface ProgramCategoryItem {
  ticketCategoryId: string
  name: string
  /** 票价，十进制字符串 */
  price: string
  total: number
  remain: number
  showTimeId: string
}

/** 节目摘要条目 */
export interface ProgramSummaryItem {
  programId: string
  title: string
  city: string
  venue: string
  artists: string[]
  genres: string[]
  /** 上架状态 */
  listed: number
  /** 开售时间，UTC+8 字符串 */
  saleStartTime: string
  limitPerUser: number
  /** 演出时间，UTC+8 字符串 */
  showTime: string
  imageUrl: string
  /** 最低价，十进制字符串 */
  minPrice: string
  /** 最高价，十进制字符串 */
  maxPrice: string
  showTimes: ShowTimeItem[]
  categories: ProgramCategoryItem[]
}

/** 节目详情条目 */
export interface ProgramDetailItem extends ProgramSummaryItem {
  description: string
  detailImageUrls: string[] // 详情图地址，按入库顺序
  /** 当前用户是否已收藏该节目，未登录或查询失败时为 false */
  isFavorite: boolean
}

/** 节目类型树节点 */
export interface ProgramTypeItem {
  typeId: string // 类型 ID，字符串避免精度丢失
  parentId: string // 父类型 ID，0 表示根
  name: string // 类型名称
  children: ProgramTypeItem[] // 子节点，无子节点时为空数组
}

/** 节目类型树响应 */
export interface ListProgramTypesResp {
  types: ProgramTypeItem[] // 顶层根类型，空结果返回 []
}

/** 节目检索请求，未传字段视为不过滤 */
export interface SearchProgramsReq {
  /** 标题子串 */
  keyword?: string
  /** 城市，包含匹配 */
  city?: string
  genres?: string[]
  venues?: string[]
  artists?: string[]
  /** 起止日期，YYYY-MM-DD，UTC+8 */
  dateFrom?: string
  dateTo?: string
  /** 价格区间，十进制字符串 */
  priceMin?: string
  priceMax?: string
  /** 页码，从 1 起 */
  page?: number
  pageSize?: number
  sort?: 'default' | 'time' | 'price' // 排序字段，默认 default
  sortDir?: 'asc' | 'desc' // 排序方向，默认 asc
}

/** 节目检索响应 */
export interface SearchProgramsResp {
  programs: ProgramSummaryItem[]
  /** 满足过滤条件（不含分页）的命中总数 */
  total: number
}

/** 节目详情响应 */
export interface GetProgramDetailResp {
  program: ProgramDetailItem
}

/** 票档余量响应 */
export interface RemainResp {
  remain: number
}
