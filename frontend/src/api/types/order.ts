/** 创建订单请求 */
export interface CreateOrderReq {
  programId: string
  ticketCategoryId: string
  /** 1 指定座位 2 随机分配（count 固定 1） */
  type: number
  seatIds: string[]
  count: number
  /** 座位单价（元），十进制字符串 */
  price: string
  ticketUserIds: string[]
}

/** 创建订单响应 */
export interface CreateOrderResp {
  orderNo: string
  status: number
  /** 订单总价，十进制字符串 */
  orderPrice: string
}

/** 订单列表请求 */
export interface ListOrdersReq {
  /** -1 表示全部状态 */
  status?: number
  page?: number
  pageSize?: number
}

/** 订单列表条目 */
export interface OrderItem {
  orderNo: string
  programId: string
  ticketCategoryId: string
  status: number
  orderPrice: string
  /** 创建时间，UTC+8 字符串 */
  createdAt: string
  /** 节目标题 */
  title: string
  /** 节目海报地址 */
  imageUrl: string
  /** 城市，未命中为空串 */
  city: string
  /** 场馆，未命中为空串 */
  venue: string
  /** 票档名称，未命中为空串 */
  categoryName: string
  /** 票数 */
  ticketCount: number
}

/** 订单列表响应 */
export interface ListOrdersResp {
  list: OrderItem[]
  /** 满足过滤条件的订单总数 */
  total: number
}

/** 订单座位明细条目 */
export interface OrderTicketItem {
  seatId: string
  rowNo: number
  colNo: number
  price: string
  ticketCategoryId: string
  /** 票档名称，未命中为空串 */
  categoryName: string
}

/** 订单详情响应 */
export interface OrderResp {
  orderNo: string
  /** 所属节目 ID，十进制字符串 */
  programId: string
  status: number
  orderPrice: string
  createdAt: string
  /** 支付截止时间，UTC+8 字符串 */
  payDeadline: string
  /** 支付渠道，未发起过支付为空串 */
  payChannel: string
  /** 节目标题 */
  title: string
  /** 节目海报地址*/
  imageUrl: string
  /** 场馆 */
  venue: string
  /** 城市 */
  city: string
  /** 演出时间，UTC+8 字符串 */
  showTime: string
  tickets: OrderTicketItem[]
}

/** 发起支付请求 */
export interface PayOrderReq {
  /** 支付渠道，必填 */
  channel: string
}

/** 发起支付响应 */
export interface PayOrderResp {
  payUrl: string
}

/** 取消订单响应 */
export interface CancelOrderResp {
  orderNo: string
}

/** 主动退款响应 */
export interface RefundOrderResp {
  orderNo: string
}
