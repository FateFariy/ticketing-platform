import {get, post, SERVICE_BASE} from '@/api/http'
import type {
  CancelOrderResp,
  CreateOrderReq,
  CreateOrderResp,
  ListOrdersReq,
  ListOrdersResp,
  OrderResp,
  PayOrderReq,
  PayOrderResp,
  RefundOrderResp,
} from '@/api/types/order'

/** 创建订单 */
export function createOrder(body: CreateOrderReq): Promise<CreateOrderResp> {
  return post<CreateOrderResp>(`${SERVICE_BASE.order}/create`, body)
}

/** 查询当前用户的订单列表，条件走 query */
export function listOrders(query: ListOrdersReq = {}): Promise<ListOrdersResp> {
  return get<ListOrdersResp>(`${SERVICE_BASE.order}/list`, {params: query})
}

/** 查询订单详情 */
export function getOrder(orderNo: string): Promise<OrderResp> {
  return get<OrderResp>(`${SERVICE_BASE.order}/${orderNo}`)
}

/** 发起支付，返回支付链接 */
export function payOrder(orderNo: string, body: PayOrderReq): Promise<PayOrderResp> {
  return post<PayOrderResp>(`${SERVICE_BASE.order}/${orderNo}/pay`, body)
}

/** 取消订单 */
export function cancelOrder(orderNo: string): Promise<CancelOrderResp> {
  return post<CancelOrderResp>(`${SERVICE_BASE.order}/${orderNo}/cancel`)
}

/** 申请退款 */
export function refundOrder(orderNo: string): Promise<RefundOrderResp> {
  return post<RefundOrderResp>(`${SERVICE_BASE.order}/${orderNo}/refund`)
}
