import {computed, ref} from 'vue'
import {defineStore} from 'pinia'

import type {LoginResp, UserProfile} from '@/api/types/user'

import {useAssistantStore} from './assistant'

/** 登录态持久化键 */
const STORAGE_KEY = 'ticketing.auth'

/** 持久化结构：只落身份标识、双令牌与资料，不落密码 */
interface PersistedAuth {
  userId: string | null
  name: string
  avatarUrl: string
  accessToken: string
  refreshToken: string
  profile: UserProfile | null
}

/** 读取持久化登录态，缺失或解析失败一律按未登录处理 */
function readPersistedAuth(): PersistedAuth {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) {
    return {userId: null, name: '', avatarUrl: '', accessToken: '', refreshToken: '', profile: null}
  }
  try {
    const parsed = JSON.parse(raw) as Partial<PersistedAuth>
    return {
      userId: typeof parsed.userId === 'string' ? parsed.userId : null,
      name: typeof parsed.name === 'string' ? parsed.name : '',
      avatarUrl: typeof parsed.avatarUrl === 'string' ? parsed.avatarUrl : '',
      accessToken: typeof parsed.accessToken === 'string' ? parsed.accessToken : '',
      refreshToken: typeof parsed.refreshToken === 'string' ? parsed.refreshToken : '',
      profile: parsed.profile ?? null,
    }
  } catch {
    return {userId: null, name: '', avatarUrl: '', accessToken: '', refreshToken: '', profile: null}
  }
}

/**
 * 登录态 store。
 * 持久化回填在 store 定义阶段（setup 函数体首次执行时）一次性完成，
 * 之后登录态只由 actions 维护，避免每次读取 getter 都访问 localStorage。
 */
export const useAuthStore = defineStore('auth', () => {
  const persisted = readPersistedAuth()

  const userId = ref<string | null>(persisted.userId)
  const name = ref<string>(persisted.name)
  const avatarUrl = ref<string>(persisted.avatarUrl)
  const accessToken = ref<string>(persisted.accessToken)
  const refreshToken = ref<string>(persisted.refreshToken)
  const profile = ref<UserProfile | null>(persisted.profile)

  /** 是否已登录：双令牌齐备且 userId 为有效标识（"0" 与空串均视为未登录） */
  const isLoggedIn = computed(
    () =>
      accessToken.value !== '' &&
      refreshToken.value !== '' &&
      userId.value !== null &&
      userId.value !== '' &&
      userId.value !== '0',
  )

  /** 写入持久化，仅包含身份标识、双令牌与资料 */
  function persist(): void {
    const payload: PersistedAuth = {
      userId: userId.value,
      name: name.value,
      avatarUrl: avatarUrl.value,
      accessToken: accessToken.value,
      refreshToken: refreshToken.value,
      profile: profile.value,
    }
    localStorage.setItem(STORAGE_KEY, JSON.stringify(payload))
  }

  /** 登录成功后写入登录态并持久化 */
  function login(resp: LoginResp): void {
    userId.value = resp.userId
    name.value = resp.name
    avatarUrl.value = resp.avatarUrl
    accessToken.value = resp.accessToken
    refreshToken.value = resp.refreshToken
    persist()
  }

  /** 静默续期成功后更新双令牌并持久化；refresh token 不轮换，保持原值 */
  function setTokens(nextAccessToken: string, nextRefreshToken: string): void {
    accessToken.value = nextAccessToken
    refreshToken.value = nextRefreshToken
    persist()
  }

  /** 写入当前用户资料并持久化，同步昵称与头像 */
  function setProfile(next: UserProfile): void {
    profile.value = next
    name.value = next.name
    avatarUrl.value = next.avatarUrl
    persist()
  }

  /** 清空登录态并移除持久化，同时中止助手运行并清理该用户的会话状态 */
  function logout(): void {
    const previousUserId = userId.value
    userId.value = null
    name.value = ''
    avatarUrl.value = ''
    accessToken.value = ''
    refreshToken.value = ''
    profile.value = null
    localStorage.removeItem(STORAGE_KEY)
    useAssistantStore().reset(previousUserId)
  }

  return {
    userId,
    name,
    avatarUrl,
    accessToken,
    refreshToken,
    profile,
    isLoggedIn,
    login,
    setTokens,
    setProfile,
    logout
  }
})
