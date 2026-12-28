import type {ComputedRef, Ref} from 'vue'
import {computed, ref, watch} from 'vue'
import {useRoute} from 'vue-router'

import {BizError} from '@/api/http'
import {cancelOrder, createOrder, payOrder} from '@/api/order'
import {getProgramDetail, getRemain} from '@/api/program'
import {listTicketUsers} from '@/api/user'
import type {ProgramCategoryItem, ShowTimeItem} from '@/api/types/program'
import type {TicketUserItem} from '@/api/types/user'

import {canConfirmOrder, CONFIRM_QUANTITY} from './orderConfirmValidation'

/** 业务码：节目不存在 */
const CODE_PROGRAM_NOT_FOUND = 3001
/** 业务码：余票不足 */
const CODE_NO_TICKETS = 3003
/** 业务码：超出限购 */
const CODE_LIMIT_EXCEEDED = 4006
/** 业务码：下单价格不符 */
const CODE_PRICE_MISMATCH = 4007
/** 业务码：渠道异常 */
const CODE_PAY_CHANNEL_MIN = 5001
const CODE_PAY_CHANNEL_MAX = 5004

/** 支付渠道 */
export type PayChannel = 'alipay' | 'wechat' | 'unionpay'
/** 三步进度状态 */
export type StepState = 'pending' | 'active' | 'done' | 'failed'
/** 错误呈现方式 */
export type ErrorKind = 'soldout' | 'inline' | 'payment' | 'generic'

/** 渠道选项 */
export interface ChannelOption {
  value: PayChannel
  label: string
}

/** 渠道固定选项，顺序即展示顺序 */
export const CHANNEL_OPTIONS: ChannelOption[] = [
  {value: 'alipay', label: '支付宝'},
  {value: 'wechat', label: '微信支付'},
  {value: 'unionpay', label: '银联云闪付'},
]

export interface UseOrderConfirm {
  loading: Ref<boolean>
  notFound: Ref<boolean>
  failed: Ref<boolean>
  title: ComputedRef<string>
  imageUrl: ComputedRef<string>
  showTime: ComputedRef<string>
  venue: ComputedRef<string>
  categoryName: ComputedRef<string>
  price: ComputedRef<string>
  /** 固定购票数量，与购票人数量一一对应 */
  quantity: number
  limitPerUser: Ref<number>
  ticketUsers: Ref<TicketUserItem[]>
  selectedTicketUserIds: Ref<string[]>
  channel: Ref<PayChannel>
  remain: Ref<number>
  canSubmit: ComputedRef<boolean>
  submitting: Ref<boolean>
  steps: Ref<StepState[]>
  errorKind: Ref<ErrorKind | ''>
  errorMessage: Ref<string>
  soldoutTick: Ref<number>
  orderNo: Ref<string>
  load: () => Promise<void>
  retry: () => Promise<void>
  setTicketUsers: (ids: string[]) => void
  selectChannel: (value: string) => void
  submit: () => Promise<void>
  retryPay: () => Promise<void>
  cancel: () => Promise<void>
}

/** 确认订单页的加载、选购、两步串行提交与错误分层 */
export function useOrderConfirm(): UseOrderConfirm {
  const route = useRoute()
  const loading = ref(false)
  const notFound = ref(false)
  const failed = ref(false)
  const programTitle = ref('')
  const programImageUrl = ref('')
  const programVenue = ref('')
  const limitPerUser = ref(0)
  const showTimeItem = ref<ShowTimeItem | null>(null)
  const categoryItem = ref<ProgramCategoryItem | null>(null)
  const ticketUsers = ref<TicketUserItem[]>([])
  const selectedTicketUserIds = ref<string[]>([])
  const channel = ref<PayChannel>('alipay')
  const remain = ref(0)
  const remainChecked = ref(false)
  const submitting = ref(false)
  const steps = ref<StepState[]>(['pending', 'pending', 'pending'])
  const errorKind = ref<ErrorKind | ''>('')
  const errorMessage = ref('')
  const soldoutTick = ref(0)
  const orderNo = ref('')

  let loadSeq = 0

  const title = computed(() => programTitle.value)
  const imageUrl = computed(() => programImageUrl.value)
  const showTime = computed(() => showTimeItem.value?.showTime ?? '')
  const venue = computed(() => programVenue.value)
  const categoryName = computed(() => categoryItem.value?.name ?? '')
  const price = computed(() => categoryItem.value?.price ?? '')

  const canSubmit = computed(
    () =>
      !submitting.value &&
      canConfirmOrder({
        quantity: CONFIRM_QUANTITY,
        ticketUserIds: selectedTicketUserIds.value,
        limitPerUser: limitPerUser.value,
        remain: remainChecked.value ? remain.value : null,
        ready: !loading.value && !notFound.value && !failed.value && price.value !== '',
      }),
  )

  function queryValue(name: string): string {
    const value = route.query[name]
    return typeof value === 'string' ? value : ''
  }

  function setError(kind: ErrorKind | '', message: string): void {
    errorKind.value = kind
    errorMessage.value = message
  }

  /** 设置某一步状态，仅当前提交流程可写入 */
  function setStep(index: number, state: StepState): void {
    const next = steps.value.slice()
    next[index] = state
    steps.value = next
  }

  function resetSteps(): void {
    steps.value = ['pending', 'pending', 'pending']
  }

  /** 依据业务码分层呈现错误，返回是否已处理 */
  function presentCreateError(error: unknown): boolean {
    const code = error instanceof BizError ? error.code : 0
    switch (code) {
      case CODE_NO_TICKETS:
        setError('soldout', '')
        soldoutTick.value += 1
        return true
      case CODE_LIMIT_EXCEEDED:
        setError('inline', '已超出本场演出的限购数量')
        return true
      case CODE_PRICE_MISMATCH:
        setError('inline', '票价已变化，请返回演出详情重新确认价格与余量')
        return true
      default:
        return false
    }
  }

  function presentPayError(error: unknown): void {
    const code = error instanceof BizError ? error.code : 0
    const channelError = code >= CODE_PAY_CHANNEL_MIN && code <= CODE_PAY_CHANNEL_MAX
    setError(
      channelError ? 'payment' : 'generic',
      channelError ? '支付渠道暂时不可用，请更换支付方式后重试' : '支付发起失败，请稍后重试',
    )
  }

  async function load(): Promise<void> {
    const programId = queryValue('programId')
    const ticketCategoryId = queryValue('ticketCategoryId')
    notFound.value = false
    failed.value = false
    setError('', '')
    orderNo.value = ''
    resetSteps()
    if (!/^\d+$/.test(programId) || !/^\d+$/.test(ticketCategoryId)) {
      notFound.value = true
      return
    }

    const seq = ++loadSeq
    loading.value = true
    try {
      const [detailResp, ticketUserResp] = await Promise.all([
        getProgramDetail(programId),
        listTicketUsers(),
      ])
      if (seq !== loadSeq) return

      const category =
        detailResp.program.categories.find(
          (item) => item.ticketCategoryId === ticketCategoryId,
        ) ?? null
      const showTime =
        category === null
          ? null
          : (detailResp.program.showTimes.find((item) => item.showTimeId === category.showTimeId) ??
            null)
      if (category === null || showTime === null) {
        notFound.value = true
        return
      }

      programTitle.value = detailResp.program.title
      programImageUrl.value = detailResp.program.imageUrl
      programVenue.value = detailResp.program.venue
      limitPerUser.value = detailResp.program.limitPerUser
      showTimeItem.value = showTime
      categoryItem.value = category
      ticketUsers.value = ticketUserResp.list
      selectedTicketUserIds.value = ticketUserResp.list[0] ? [ticketUserResp.list[0].id] : []
      channel.value = 'alipay'

      try {
        const remainResp = await getRemain(programId, ticketCategoryId)
        if (seq === loadSeq) {
          remain.value = remainResp.remain
          remainChecked.value = true
        }
      } catch {
        // 余量只做提交前置校验，失败不阻断购票信息展示
      }
    } catch (error) {
      if (seq !== loadSeq) return
      if (error instanceof BizError && error.code === CODE_PROGRAM_NOT_FOUND) {
        notFound.value = true
      } else {
        failed.value = true
      }
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  function retry(): Promise<void> {
    return load()
  }

  function setTicketUsers(ids: string[]): void {
    selectedTicketUserIds.value = [...new Set(ids)].slice(0, CONFIRM_QUANTITY)
    if (selectedTicketUserIds.value.length > 0) setError('', '')
  }

  function selectChannel(value: string): void {
    if (CHANNEL_OPTIONS.some((option) => option.value === value)) {
      channel.value = value as PayChannel
    }
    if (errorKind.value === 'payment') setError('', '')
  }

  /** 以当前渠道发起支付，成功后交由 payUrl 跳转 */
  async function initiatePay(currentOrderNo: string): Promise<void> {
    setStep(2, 'active')
    let payUrl = ''
    try {
      const resp = await payOrder(currentOrderNo, {channel: channel.value})
      payUrl = resp.payUrl
    } catch (error) {
      setStep(2, 'failed')
      presentPayError(error)
      return
    }
    if (!payUrl) {
      setStep(2, 'failed')
      setError('generic', '支付发起失败，请稍后重试')
      return
    }
    setStep(2, 'done')
    window.location.assign(payUrl)
  }

  async function submit(): Promise<void> {
    if (!canSubmit.value || submitting.value) return
    // 支付失败后订单已存在，再次提交只以同一订单重试支付
    if (orderNo.value) {
      await retryPay()
      return
    }
    const programId = queryValue('programId')
    const ticketCategoryId = queryValue('ticketCategoryId')
    setError('', '')
    submitting.value = true
    resetSteps()

    setStep(0, 'active')
    let createdOrderNo = ''
    try {
      const resp = await createOrder({
        programId,
        ticketCategoryId,
        type: 2,
        seatIds: [],
        count: CONFIRM_QUANTITY,
        price: price.value,
        ticketUserIds: selectedTicketUserIds.value.slice(),
      })
      createdOrderNo = resp.orderNo
    } catch (error) {
      setStep(0, 'failed')
      if (!presentCreateError(error)) {
        setError('generic', '下单失败，请稍后重试')
      }
      submitting.value = false
      return
    }

    orderNo.value = createdOrderNo
    setStep(0, 'done')
    setStep(1, 'done')
    await initiatePay(createdOrderNo)
    submitting.value = false
  }

  /** 渠道异常后以同一订单号换渠道重试支付 */
  async function retryPay(): Promise<void> {
    if (submitting.value || !orderNo.value) return
    submitting.value = true
    setError('', '')
    resetSteps()
    setStep(0, 'done')
    setStep(1, 'done')
    await initiatePay(orderNo.value)
    submitting.value = false
  }

  async function cancel(): Promise<void> {
    if (submitting.value || !orderNo.value) return
    submitting.value = true
    setError('', '')
    try {
      await cancelOrder(orderNo.value)
      orderNo.value = ''
      resetSteps()
    } catch {
      setError('generic', '取消订单失败，请稍后重试')
    } finally {
      submitting.value = false
    }
  }

  watch(
    () => [queryValue('programId'), queryValue('ticketCategoryId')],
    () => {
      void load()
    },
  )

  return {
    loading,
    notFound,
    failed,
    title,
    imageUrl,
    showTime,
    venue,
    categoryName,
    price,
    quantity: CONFIRM_QUANTITY,
    limitPerUser,
    ticketUsers,
    selectedTicketUserIds,
    channel,
    remain,
    canSubmit,
    submitting,
    steps,
    errorKind,
    errorMessage,
    soldoutTick,
    orderNo,
    load,
    retry,
    setTicketUsers,
    selectChannel,
    submit,
    retryPay,
    cancel,
  }
}
