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
}

/** 订单列表响应 */
export interface ListOrdersResp {
  list: OrderItem[]
}

/** 订单座位明细条目 */
export interface OrderTicketItem {
  seatId: string
  rowNo: number
  colNo: number
  price: string
  ticketCategoryId: string
}

/** 订单详情响应 */
export interface OrderResp {
  orderNo: string
  status: number
  orderPrice: string
  createdAt: string
  tickets: OrderTicketItem[]
}

/** 发起支付请求 */
export interface PayOrderReq {
  /** 支付渠道，必填 */
  channel: string
  /** 已废弃：金额统一取订单总价，服务端忽略 */
  amount?: string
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
