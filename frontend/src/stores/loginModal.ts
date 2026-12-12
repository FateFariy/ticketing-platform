import { reactive } from 'vue'

/** 弹窗状态：显隐与登录后回跳路径，与登录态职责分离 */
interface LoginModalState {
  visible: boolean
  redirect: string | null
}

/** 模块级响应式状态，供导航入口、路由守卫与接口层共享 */
export const loginModalState = reactive<LoginModalState>({
  visible: false,
  redirect: null,
})

/** 唤起弹窗；已有待回跳路径时不覆盖，避免并发触发丢失更早的目标路径 */
export function open(redirect?: string): void {
  if (redirect && !loginModalState.redirect) {
    loginModalState.redirect = redirect
  }
  loginModalState.visible = true
}

/** 关闭弹窗并清除回跳路径，不改动本地登录态 */
export function close(): void {
  loginModalState.visible = false
  loginModalState.redirect = null
}
