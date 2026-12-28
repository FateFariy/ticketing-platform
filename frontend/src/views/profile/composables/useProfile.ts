import type {Ref} from 'vue'
import {ref} from 'vue'

import {listOrders} from '@/api/order'
import type {OrderItem} from '@/api/types/order'
import {
  addTicketUser as createTicketUser,
  deleteTicketUser as removeTicketUser,
  getMe,
  listTicketUsers,
} from '@/api/user'
import type {AddTicketUserReq, TicketUserItem, UserProfile} from '@/api/types/user'
import {useAuthStore} from '@/stores/auth'

/** 最近订单固定取数条数 */
const RECENT_ORDER_SIZE = 4
/** 删除失败提示统一文案，不回显后端错误码 */
const DELETE_FAILED_MESSAGE = '删除失败，请稍后重试'

/** 个人资料页数据层：账号资料、最近订单、购票人三块独立取数与降级 */
export interface UseProfile {
  profile: Ref<UserProfile | null>
  profileFailed: Ref<boolean>
  orders: Ref<OrderItem[]>
  ordersFailed: Ref<boolean>
  ticketUsers: Ref<TicketUserItem[]>
  ticketUsersFailed: Ref<boolean>
  ticketDeleteError: Ref<string>
  loadProfile: () => Promise<void>
  loadOrders: () => Promise<void>
  loadTicketUsers: () => Promise<void>
  retryProfile: () => Promise<void>
  retryOrders: () => Promise<void>
  retryTicketUsers: () => Promise<void>
  deleteTicketUser: (ticketUserId: string) => Promise<void>
  clearTicketDeleteError: () => void
  addTicketUser: (body: AddTicketUserReq) => Promise<void>
}

/**
 * 个人资料数据层：三块数据各自持有状态与失败态，重试只重取对应块；
 * 删除购票人成功后本地移除并按当前列表长度派生计数。
 */
export function useProfile(): UseProfile {
  const auth = useAuthStore()
  const profile: Ref<UserProfile | null> = ref<UserProfile | null>(null)
  const profileFailed: Ref<boolean> = ref(false)
  const orders: Ref<OrderItem[]> = ref<OrderItem[]>([])
  const ordersFailed: Ref<boolean> = ref(false)
  const ticketUsers: Ref<TicketUserItem[]> = ref<TicketUserItem[]>([])
  const ticketUsersFailed: Ref<boolean> = ref(false)
  const ticketDeleteError: Ref<string> = ref('')

  // 各块请求序号：仅最后一次请求可写入，过期响应一律丢弃
  let profileSeq = 0
  let ordersSeq = 0
  let ticketSeq = 0

  /** 取账号资料 */
  async function loadProfile(): Promise<void> {
    const seq = ++profileSeq
    try {
      const resp = await getMe()
      if (seq !== profileSeq) return
      profile.value = resp
      auth.setProfile(resp)
      profileFailed.value = false
    } catch {
      if (seq !== profileSeq) return
      profileFailed.value = true
    }
  }

  /** 取最近订单 */
  async function loadOrders(): Promise<void> {
    const seq = ++ordersSeq
    try {
      const resp = await listOrders({page: 1, pageSize: RECENT_ORDER_SIZE})
      if (seq !== ordersSeq) return
      orders.value = resp.list
      ordersFailed.value = false
    } catch {
      if (seq !== ordersSeq) return
      ordersFailed.value = true
    }
  }

  /** 取购票人列表 */
  async function loadTicketUsers(): Promise<void> {
    const seq = ++ticketSeq
    try {
      const resp = await listTicketUsers()
      if (seq !== ticketSeq) return
      ticketUsers.value = resp.list
      ticketUsersFailed.value = false
    } catch {
      if (seq !== ticketSeq) return
      ticketUsersFailed.value = true
    }
  }

  function retryProfile(): Promise<void> {
    return loadProfile()
  }

  function retryOrders(): Promise<void> {
    return loadOrders()
  }

  function retryTicketUsers(): Promise<void> {
    return loadTicketUsers()
  }

  /** 清空上一次删除失败提示 */
  function clearTicketDeleteError(): void {
    ticketDeleteError.value = ''
  }

  /** 删除购票人：成功后本地移除，失败保留原条目并置不含错误码的提示 */
  async function deleteTicketUser(ticketUserId: string): Promise<void> {
    ticketDeleteError.value = ''
    try {
      await removeTicketUser(ticketUserId)
    } catch {
      ticketDeleteError.value = DELETE_FAILED_MESSAGE
      return
    }
    ticketUsers.value = ticketUsers.value.filter((item) => item.id !== ticketUserId)
  }

  /** 新增购票人：成功后重取列表，失败向上抛出供弹窗展示 */
  async function addTicketUser(body: AddTicketUserReq): Promise<void> {
    await createTicketUser(body)
    await loadTicketUsers()
  }

  return {
    profile,
    profileFailed,
    orders,
    ordersFailed,
    ticketUsers,
    ticketUsersFailed,
    ticketDeleteError,
    loadProfile,
    loadOrders,
    loadTicketUsers,
    retryProfile,
    retryOrders,
    retryTicketUsers,
    deleteTicketUser,
    clearTicketDeleteError,
    addTicketUser,
  }
}
