import type {Ref, WatchStopHandle} from 'vue'
import {ref, watch} from 'vue'

/** 收藏按钮的外部依赖，注入以便脱离 store 与网络层单测 */
export interface FavoriteToggleDeps {
  isLoggedIn: () => boolean
  openLoginModal: () => void
  addFavorite: (programId: string) => Promise<void>
  deleteFavorite: (programId: string) => Promise<void>
}

/** 收藏按钮状态机参数 */
export interface FavoriteToggleOptions {
  programId: string
  initialFavorite: () => boolean
  deps: FavoriteToggleDeps
  /** 点击且通过守卫后、请求发出前触发 */
  onOptimistic?: (favorited: boolean, programId: string) => void
  /** 请求结算后触发，携带最终收藏态（成功或回滚后） */
  onSettled?: (favorited: boolean, programId: string) => void
  /** 失败提示自动消失时长（毫秒） */
  errorDuration?: number
}

/** 收藏切换状态机返回值 */
export interface UseFavoriteToggle {
  favorited: Ref<boolean>
  pending: Ref<boolean>
  error: Ref<boolean>
  toggle: () => Promise<void>
  dispose: () => void
}

/** 失败提示停留时长 */
const ERROR_DURATION = 3000

/**
 * 收藏按钮状态机：登录守卫、pending 防重、乐观切换与失败回滚、登录态校正与错误自动消失。
 * 调用方负责在组件卸载时调用 dispose 清理监听与定时器。
 */
export function useFavoriteToggle(options: FavoriteToggleOptions): UseFavoriteToggle {
  const favorited = ref(options.initialFavorite())
  const pending = ref(false)
  const error = ref(false)
  const stops: WatchStopHandle[] = []
  // 登录态或初态被外部校正后，作废在途请求的结果，防止旧响应覆盖新状态
  let generation = 0
  let disposed = false
  let errorTimer: ReturnType<typeof setTimeout> | undefined

  function clearError(): void {
    if (errorTimer) clearTimeout(errorTimer)
    errorTimer = undefined
    error.value = false
  }

  function showError(): void {
    clearError()
    error.value = true
    errorTimer = setTimeout(() => {
      error.value = false
      errorTimer = undefined
    }, options.errorDuration ?? ERROR_DURATION)
  }

  stops.push(
    watch(
      options.initialFavorite,
      (value) => {
        if (!pending.value) {
          generation += 1
          favorited.value = value
          clearError()
        }
      },
      {flush: 'sync'},
    ),
  )

  stops.push(
    watch(
      options.deps.isLoggedIn,
      (loggedIn) => {
        if (!loggedIn) {
          generation += 1
          favorited.value = false
          clearError()
        }
      },
      {flush: 'sync'},
    ),
  )

  async function toggle(): Promise<void> {
    if (pending.value || disposed) return
    if (!options.deps.isLoggedIn()) {
      options.deps.openLoginModal()
      return
    }
    const previous = favorited.value
    const next = !previous
    const currentGeneration = generation
    favorited.value = next
    pending.value = true
    clearError()
    options.onOptimistic?.(next, options.programId)
    try {
      if (next) {
        await options.deps.addFavorite(options.programId)
      } else {
        await options.deps.deleteFavorite(options.programId)
      }
    } catch {
      if (currentGeneration === generation && options.deps.isLoggedIn()) {
        favorited.value = previous
        showError()
      }
    } finally {
      if (!disposed) {
        pending.value = false
        options.onSettled?.(favorited.value, options.programId)
      }
    }
  }

  function dispose(): void {
    disposed = true
    clearError()
    for (const stop of stops) stop()
  }

  return {favorited, pending, error, toggle, dispose}
}
