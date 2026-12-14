import { onUnmounted, ref, watch } from 'vue'
import type { Ref } from 'vue'

import { BizError } from '@/api/http'
import { cancelOrder, getOrder, refundOrder } from '@/api/order'
import type { OrderResp } from '@/api/types/order'

/** 业务码：订单不存在或不属于当前用户 */
const CODE_ORDER_NOT_FOUND = 4001
/** 业务码：当前订单状态不允许该流转 */
const CODE_ILLEGAL_TRANSITION = 4003
/** 回跳查单的轮询间隔与最大次数 */
const PAY_CHECK_INTERVAL = 1000
const PAY_CHECK_LIMIT = 10
/** 详情加载失败文案，不回显后端错误码 */
const ORDER_FAILED_MESSAGE = '加载失败，请稍后重试'
/** 操作失败文案，不回显后端错误码 */
const ACTION_FAILED_MESSAGE = '操作失败，请稍后重试'

export interface UseOrderDetail {
  order: Ref<OrderResp | null>
  notFound: Ref<boolean>
  failed: Ref<boolean>
  failedMessage: Ref<string>
  actionError: Ref<string>
  payConfirming: Ref<boolean>
  payCheckTimedOut: Ref<boolean>
  startPayReturnCheck: () => Promise<void>
  loadOrder: () => Promise<void>
  retry: () => Promise<void>
  cancel: () => Promise<void>
  refund: () => Promise<void>
}

/** 订单详情数据层：加载、过期响应丢弃、异常态判定与状态操作后原地刷新 */
export function useOrderDetail(orderNo: Ref<string>): UseOrderDetail {
  const order = ref<OrderResp | null>(null)
  const notFound = ref(false)
  const failed = ref(false)
  const failedMessage = ref('')
  const actionError = ref('')
  const payConfirming = ref(false)
  const payCheckTimedOut = ref(false)
  let payCheckTimer: number | undefined

  // 详情请求序号：仅最后一次请求可写入数据，过期响应一律丢弃
  let requestSeq = 0

  function errorCode(error: unknown): number {
    return error instanceof BizError ? error.code : 0
  }

  async function loadOrder(): Promise<void> {
    const current = orderNo.value
    if (!current) return
    const seq = ++requestSeq
    failedMessage.value = ''
    try {
      const resp = await getOrder(current)
      if (seq !== requestSeq) return
      order.value = resp
      notFound.value = false
      failed.value = false
    } catch (error) {
      if (seq !== requestSeq) return
      order.value = null
      if (errorCode(error) === CODE_ORDER_NOT_FOUND) {
        notFound.value = true
        failed.value = false
        return
      }
      notFound.value = false
      failed.value = true
      failedMessage.value = ORDER_FAILED_MESSAGE
    }
  }

  async function retry(): Promise<void> {
    await loadOrder()
  }

  function stopPayCheck(): void {
    if (payCheckTimer !== undefined) {
      window.clearInterval(payCheckTimer)
      payCheckTimer = undefined
    }
  }

  async function startPayReturnCheck(): Promise<void> {
    stopPayCheck()
    payCheckTimedOut.value = false
    payConfirming.value = true
    await loadOrder()
    if (!order.value || order.value.status !== 0) {
      payConfirming.value = false
      return
    }
    let attempts = 0
    payCheckTimer = window.setInterval(() => {
      attempts += 1
      if (attempts >= PAY_CHECK_LIMIT || !order.value || order.value.status !== 0) {
        stopPayCheck()
        payConfirming.value = false
        payCheckTimedOut.value = order.value?.status === 0
        return
      }
      void loadOrder()
    }, PAY_CHECK_INTERVAL)
  }

  onUnmounted(stopPayCheck)

  async function runAction(action: (current: string) => Promise<unknown>): Promise<void> {
    const current = orderNo.value
    if (!current) return
    actionError.value = ''
    try {
      await action(current)
    } catch (error) {
      actionError.value = ACTION_FAILED_MESSAGE
      // 非法流转以服务端重绘为准，仍重新加载详情
      if (errorCode(error) === CODE_ILLEGAL_TRANSITION) {
        await loadOrder()
      }
      return
    }
    await loadOrder()
  }

  function cancel(): Promise<void> {
    return runAction(cancelOrder)
  }

  function refund(): Promise<void> {
    return runAction(refundOrder)
  }

  watch(orderNo, () => {
    stopPayCheck()
    payConfirming.value = false
    payCheckTimedOut.value = false
    void loadOrder()
  })

  return {
    order,
    notFound,
    failed,
    failedMessage,
    actionError,
    payConfirming,
    payCheckTimedOut,
    startPayReturnCheck,
    loadOrder,
    retry,
    cancel,
    refund,
  }
}
