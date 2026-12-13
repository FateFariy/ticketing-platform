import { ref } from 'vue'
import type { Ref } from 'vue'

import { cancelOrder, listOrders, refundOrder } from '@/api/order'
import type { ListOrdersReq, OrderItem } from '@/api/types/order'

/** 每页固定条数 */
const PAGE_SIZE = 20
/** 「全部」页签的状态值 */
const STATUS_ALL = -1
/** 操作失败提示统一文案，不回显后端错误码 */
const ACTION_FAILED_MESSAGE = '操作失败，请稍后重试'
/** 列表加载失败提示统一文案，不回显后端错误码 */
const LIST_FAILED_MESSAGE = '加载失败，请稍后重试'

/** 我的订单列表：状态筛选、分页与原地操作的响应式状态 */
export interface UseMeOrders {
  status: Ref<number>
  page: Ref<number>
  pageSize: number
  orders: Ref<OrderItem[]>
  total: Ref<number>
  failed: Ref<boolean>
  failedMessage: Ref<string>
  actionError: Ref<string>
  loadOrders: () => Promise<void>
  selectStatus: (status: number) => void
  goToPage: (page: number) => void
  retry: () => Promise<void>
  cancel: (orderNo: string) => Promise<void>
  refund: (orderNo: string) => Promise<void>
}

/** 我的订单数据层：状态筛选、分页、过期响应丢弃与取消退款原地刷新 */
export function useMeOrders(): UseMeOrders {
  const status: Ref<number> = ref(STATUS_ALL)
  const page: Ref<number> = ref(1)
  const orders: Ref<OrderItem[]> = ref<OrderItem[]>([])
  const total: Ref<number> = ref(0)
  const failed: Ref<boolean> = ref(false)
  const failedMessage: Ref<string> = ref('')
  const actionError: Ref<string> = ref('')

  // 列表请求序号：仅最后一次请求可写入数据，过期响应一律丢弃
  let requestSeq = 0

  /** 按当前状态与页码拉取订单；刷新失败时可选择保留列表并只置行内提示 */
  async function loadOrders(keepListOnFailure = false): Promise<void> {
    const seq = ++requestSeq
    const query: ListOrdersReq = { status: status.value, page: page.value, pageSize: PAGE_SIZE }
    try {
      const resp = await listOrders(query)
      if (seq !== requestSeq) {
        return
      }
      orders.value = resp.list
      total.value = resp.total
      failed.value = false
      failedMessage.value = ''
      actionError.value = ''
    } catch {
      if (seq !== requestSeq) {
        return
      }
      if (keepListOnFailure) {
        actionError.value = ACTION_FAILED_MESSAGE
        return
      }
      failed.value = true
      failedMessage.value = LIST_FAILED_MESSAGE
    }
  }

  /** 切换状态页签：重置到第一页并重新加载 */
  function selectStatus(next: number): void {
    if (next === status.value) {
      return
    }
    status.value = next
    page.value = 1
    void loadOrders()
  }

  /** 翻页：保留当前状态，仅更新页码 */
  function goToPage(next: number): void {
    if (next === page.value) {
      return
    }
    page.value = next
    void loadOrders()
  }

  /** 失败态重试：沿用当前筛选条件重新加载 */
  async function retry(): Promise<void> {
    await loadOrders()
  }

  /** 取消或退款成功后原地刷新当前页；失败保留列表并置不含错误码的提示 */
  async function runAction(
    action: (orderNo: string) => Promise<unknown>,
    orderNo: string
  ): Promise<void> {
    actionError.value = ''
    try {
      await action(orderNo)
    } catch {
      actionError.value = ACTION_FAILED_MESSAGE
      return
    }
    // 刷新失败保留原列表并置行内提示，不进入整页失败态
    await loadOrders(true)
  }

  function cancel(orderNo: string): Promise<void> {
    return runAction(cancelOrder, orderNo)
  }

  function refund(orderNo: string): Promise<void> {
    return runAction(refundOrder, orderNo)
  }

  return {
    status,
    page,
    pageSize: PAGE_SIZE,
    orders,
    total,
    failed,
    failedMessage,
    actionError,
    loadOrders,
    selectStatus,
    goToPage,
    retry,
    cancel,
    refund,
  }
}
