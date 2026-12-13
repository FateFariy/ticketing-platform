import { REFRESH_PATH, del, get, post, put, silentRefresh } from '@/api/http'
import type {
  AddTicketUserReq,
  AddTicketUserResp,
  ListTicketUserResp,
  ListWishlistReq,
  ListWishlistResp,
  LoginReq,
  LoginResp,
  LogoutReq,
  RefreshReq,
  RefreshResp,
  RegisterReq,
  RegisterResp,
  UpdatePasswordReq,
  UserProfile,
} from '@/api/types/user'
import { useAuthStore } from '@/stores/auth'

/** 注册新用户 */
export function register(body: RegisterReq): Promise<RegisterResp> {
  return post<RegisterResp>('/users', body, { anonymous: true })
}

/** 登录，返回用户 ID 与访问、刷新双令牌 */
export function login(body: LoginReq): Promise<LoginResp> {
  return post<LoginResp>('/users/login', body, { anonymous: true })
}

/** 刷新访问令牌；服务端不轮换 refresh token */
export function refresh(body: RefreshReq): Promise<RefreshResp> {
  return post<RefreshResp>(REFRESH_PATH, body, { anonymous: true, skipRefresh: true })
}

/**
 * 登出：先确保持有有效的访问令牌（必要时静默续期），再请求服务端删除双登录态，
 * 使服务端的访问与刷新令牌同时失效；无论请求是否成功都清理本地登录态。
 */
export async function logout(): Promise<void> {
  const auth = useAuthStore()
  const currentToken = auth.accessToken
  try {
    if (!currentToken) {
      return
    }
    let accessToken = currentToken
    try {
      accessToken = await silentRefresh()
    } catch {
      // 续期失败时仍用原令牌尝试登出，由服务端按令牌自证语义处理
    }
    const body: LogoutReq = { token: accessToken }
    await post<void>('/users/logout', body, { anonymous: true })
  } finally {
    auth.logout()
  }
}

/** 查询当前登录用户的账号信息 */
export function getMe(): Promise<UserProfile> {
  return get<UserProfile>('/users/me')
}

/** 修改当前登录用户的密码 */
export function updatePassword(body: UpdatePasswordReq): Promise<void> {
  return put<void>('/users/me/password', body)
}

/** 查询当前用户的购票人列表 */
export function listTicketUsers(): Promise<ListTicketUserResp> {
  return get<ListTicketUserResp>('/ticket-users')
}

/** 新增购票人 */
export function addTicketUser(body: AddTicketUserReq): Promise<AddTicketUserResp> {
  return post<AddTicketUserResp>('/ticket-users', body)
}

/** 按 ID 删除购票人 */
export function deleteTicketUser(ticketUserId: string): Promise<void> {
  return del<void>(`/ticket-users/${ticketUserId}`)
}

/** 查询当前用户的收藏清单，分页参数缺省由服务端取 1 与 20 */
export function listWishlist(params: ListWishlistReq = {}): Promise<ListWishlistResp> {
  return get<ListWishlistResp>('/wishlists', { params })
}

/** 新增节目收藏 */
export function addWishlist(programId: string): Promise<void> {
  return post<void>('/wishlists', { programId })
}

/** 取消节目收藏 */
export function deleteWishlist(programId: string): Promise<void> {
  return del<void>(`/wishlists/${programId}`)
}
