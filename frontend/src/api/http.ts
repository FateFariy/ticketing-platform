import axios, {
  type AxiosRequestConfig,
  type AxiosResponse,
  type InternalAxiosRequestConfig,
} from 'axios'

import type {RefreshResp} from '@/api/types/user'
import {useAuthStore} from '@/stores/auth'
import {open as openLoginModal} from '@/stores/loginModal'

/** 业务码：令牌无效，JWT 有效但与登录态存储不一致（已登出或他处登录覆盖） */
const CODE_TOKEN_INVALID = 1004
/** 业务码：令牌过期，可凭 refresh token 静默续期 */
const CODE_TOKEN_EXPIRE = 1005
/** 业务码：服务不可用，网络错误、超时等传输层失败统一映射到此码 */
const CODE_UNAVAILABLE = 1006

/** 服务级业务前缀（相对 VITE_API_BASE），与后端各服务 rest.WithPrefix 一一对应 */
export const SERVICE_BASE = {
  user: '/user',
  program: '/program',
  order: '/order',
  pay: '/pay',
  assistant: '/assistant',
} as const

/** 续期端点路径：公开端点，不要求 Bearer 身份 */
export const REFRESH_PATH = `${SERVICE_BASE.user}/refresh`

/** 请求配置扩展：控制身份注入与静默续期行为 */
export interface AuthRequestConfig extends AxiosRequestConfig {
  /** 公开端点标记：不注入 Authorization 头 */
  anonymous?: boolean
  /** 跳过静默续期，供续期请求自身使用，避免续期请求再次触发续期形成递归 */
  skipRefresh?: boolean
  /** 标记该请求已在令牌过期后重放过一次，避免同一请求被无限重放 */
  retriedAfterRefresh?: boolean
}

/** 后端统一响应信封：code=0 为成功，data 可能缺省 */
interface RespEnvelope {
  code: number
  msg: string
  data?: unknown
}

/** BizError 业务错误，携带后端业务码（网络/超时统一用 1006） */
export class BizError extends Error {
  code: number

  constructor(code: number, msg: string) {
    super(msg)
    this.name = 'BizError'
    this.code = code
  }
}

const http = axios.create({
  baseURL: import.meta.env.VITE_API_BASE,
  timeout: 10000,
})

/**
 * 静默续期：凭本地 refresh token 换发新 access token，成功后写回登录态。
 * 续期失败（refresh 过期、登录态已销毁、网络异常）时抛出 BizError，由调用方决定是否清理登录态。
 */
export async function silentRefresh(): Promise<string> {
  const auth = useAuthStore()
  if (!auth.refreshToken) {
    throw new BizError(CODE_TOKEN_EXPIRE, '登录已过期')
  }
  const resp = await post<RefreshResp>(
    REFRESH_PATH,
    {refreshToken: auth.refreshToken},
    {anonymous: true, skipRefresh: true},
  )
  if (!resp.accessToken) {
    throw new BizError(CODE_TOKEN_EXPIRE, '登录已过期')
  }
  auth.setTokens(resp.accessToken, auth.refreshToken)
  return resp.accessToken
}

// 请求拦截：受保护请求统一附加 Bearer 头；公开端点与无令牌时不设置该头
http.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const auth = useAuthStore()
  const control = config as AuthRequestConfig
  if (auth.accessToken && !control.anonymous) {
    config.headers.Authorization = `Bearer ${auth.accessToken}`
  }
  return config
})

// 响应拦截：成功解包 data；令牌过期先静默续期并重放原请求，令牌失效清理登录态并唤起弹窗
http.interceptors.response.use(
  async (response: AxiosResponse) => {
    const envelope = response.data as RespEnvelope
    if (envelope.code === 0) {
      // 此处断言仅为满足拦截器「返回 AxiosResponse」的签名约束，
      // 实际返回的是已解包的 data，调用方经 request<T> 拿到真实类型
      return envelope.data as unknown as AxiosResponse
    }
    const control = response.config as AuthRequestConfig
    if (envelope.code === CODE_TOKEN_EXPIRE && !control.skipRefresh && !control.retriedAfterRefresh) {
      // 令牌过期：静默续期成功后重放原请求；续期失败才清理登录态并唤起弹窗
      try {
        await silentRefresh()
      } catch {
        useAuthStore().logout()
        openLoginModal()
        throw new BizError(envelope.code, envelope.msg)
      }
      control.retriedAfterRefresh = true
      return await http.request(control)
    }
    if (envelope.code === CODE_TOKEN_INVALID) {
      // 令牌无效：经模块级信号唤起弹窗，不 import router，避免循环依赖
      useAuthStore().logout()
      openLoginModal()
    }
    throw new BizError(envelope.code, envelope.msg)
  },
  () => {
    // 网络错误、超时、请求取消等传输层失败统一映射为不可用
    throw new BizError(CODE_UNAVAILABLE, '服务暂不可用')
  },
)

/** 发起请求并返回已解包的 data，失败抛 BizError */
export function request<T>(config: AuthRequestConfig): Promise<T> {
  // 响应拦截器已把 AxiosResponse 替换为 data 本体，故断言为 Promise<T>
  return http.request(config) as unknown as Promise<T>
}

/** GET 请求 */
export function get<T>(url: string, config?: AuthRequestConfig): Promise<T> {
  return request<T>({...config, url, method: 'GET'})
}

/** POST 请求 */
export function post<T>(url: string, data?: unknown, config?: AuthRequestConfig): Promise<T> {
  return request<T>({...config, url, method: 'POST', data})
}

/** PUT 请求 */
export function put<T>(url: string, data?: unknown, config?: AuthRequestConfig): Promise<T> {
  return request<T>({...config, url, method: 'PUT', data})
}

/** DELETE 请求；命名为 del 以避开 JS 保留字，data 用于携带删除条件的 JSON body */
export function del<T>(url: string, data?: unknown, config?: AuthRequestConfig): Promise<T> {
  return request<T>({...config, url, method: 'DELETE', data})
}
