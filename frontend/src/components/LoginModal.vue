<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import { BizError } from '@/api/http'
import { login as loginRequest, register as registerRequest } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import { close, loginModalState } from '@/stores/loginModal'

type AuthView = 'login' | 'register'

const DEMO_MOBILE = '13800006688'
const DEMO_PASSWORD = '123456'

const router = useRouter()
const auth = useAuthStore()

const view = ref<AuthView>('login')
const submitting = ref(false)

const loginHeading = ref<HTMLHeadingElement | null>(null)
const registerHeading = ref<HTMLHeadingElement | null>(null)
const mobileInput = ref<HTMLInputElement | null>(null)
const passwordInput = ref<HTMLInputElement | null>(null)
const regNameInput = ref<HTMLInputElement | null>(null)
const regMobileInput = ref<HTMLInputElement | null>(null)
const regPasswordInput = ref<HTMLInputElement | null>(null)
const regConfirmInput = ref<HTMLInputElement | null>(null)

const mobile = ref(DEMO_MOBILE)
const password = ref(DEMO_PASSWORD)
const loginError = ref('')

const regName = ref('')
const regMobile = ref('')
const regPassword = ref('')
const regConfirmPassword = ref('')
const regError = ref('')

/** 切换视图只清提示、聚焦当前标题，不改动已填内容 */
function switchView(next: AuthView): void {
  view.value = next
  loginError.value = ''
  regError.value = ''
  const heading = next === 'login' ? loginHeading.value : registerHeading.value
  heading?.focus({ preventScroll: true })
}

/** 关闭弹窗后复位视图、演示预填与两态提示 */
function resetModal(): void {
  view.value = 'login'
  mobile.value = DEMO_MOBILE
  password.value = DEMO_PASSWORD
  regName.value = ''
  regMobile.value = ''
  regPassword.value = ''
  regConfirmPassword.value = ''
  loginError.value = ''
  regError.value = ''
}

watch(
  () => loginModalState.visible,
  (visible) => {
    if (!visible) {
      resetModal()
    }
  },
)

/** 登录提交：单错误框展示首个校验失败项，服务端错误原样展示并清空密码 */
async function handleLoginSubmit(): Promise<void> {
  if (submitting.value) {
    return
  }
  loginError.value = ''
  const mobileInvalid = !/^\d{11}$/.test(mobile.value.trim())
  const passwordInvalid = password.value.length < 6 || password.value.length > 20
  if (mobileInvalid || passwordInvalid) {
    loginError.value = mobileInvalid ? '请输入 11 位手机号' : '密码长度需为 6 至 20 位'
    const target = mobileInvalid ? mobileInput.value : passwordInput.value
    target?.focus()
    return
  }
  submitting.value = true
  try {
    const resp = await loginRequest({ mobile: mobile.value.trim(), password: password.value })
    auth.login(resp)
    const redirect = loginModalState.redirect
    close()
    if (redirect) {
      router.push(redirect).catch(() => undefined)
    }
  } catch (err) {
    loginError.value = err instanceof BizError ? err.message : '登录失败，请稍后重试'
    password.value = ''
    mobileInput.value?.focus()
  } finally {
    submitting.value = false
  }
}

/** 注册提交：先校验再注册并自动登录；失败保留手机号与昵称，清空密码与确认密码 */
async function handleRegisterSubmit(): Promise<void> {
  if (submitting.value) {
    return
  }
  regError.value = ''
  const nameEmpty = regName.value.trim() === ''
  const mobileInvalid = !/^\d{11}$/.test(regMobile.value.trim())
  const passwordInvalid = regPassword.value.length < 6 || regPassword.value.length > 20
  const confirmInvalid = regConfirmPassword.value !== regPassword.value
  if (nameEmpty || mobileInvalid || passwordInvalid || confirmInvalid) {
    if (nameEmpty) {
      regError.value = '请输入昵称'
      regNameInput.value?.focus()
    } else if (mobileInvalid) {
      regError.value = '请输入 11 位手机号'
      regMobileInput.value?.focus()
    } else if (passwordInvalid) {
      regError.value = '密码长度需为 6 至 20 位'
      regPasswordInput.value?.focus()
    } else {
      regError.value = '两次输入的密码不一致'
      regConfirmInput.value?.focus()
    }
    return
  }
  submitting.value = true
  const registerMobile = regMobile.value.trim()
  const registerName = regName.value.trim()
  const registerPassword = regPassword.value
  try {
    await registerRequest({ mobile: registerMobile, name: registerName, password: registerPassword })
    const resp = await loginRequest({ mobile: registerMobile, password: registerPassword })
    auth.login(resp)
    const redirect = loginModalState.redirect
    close()
    if (redirect) {
      router.push(redirect).catch(() => undefined)
    }
  } catch (err) {
    regError.value = err instanceof BizError ? err.message : '注册失败，请稍后重试'
    regPassword.value = ''
    regConfirmPassword.value = ''
    regMobileInput.value?.focus()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="loginModalState.visible"
      class="login-modal"
      role="dialog"
      aria-modal="true"
      :aria-label="view === 'login' ? '登录' : '注册'"
    >
      <div class="login-modal__scrim"></div>
      <section class="login-modal__panel">
        <div class="login-modal__art">
          <div class="login-modal__art-brand">
            <b>聚票</b>
            <span>Performing Arts</span>
          </div>
          <h2 class="login-modal__art-headline">好演出，<br />不用抢</h2>
          <p class="login-modal__art-sub">一站选座 · 安心入场</p>
          <p class="login-modal__art-desc">实时余票 · 电子票核验 · 15 分钟占座</p>
          <div class="login-modal__art-rule" aria-hidden="true"></div>
          <div class="login-modal__art-stats">
            <div>
              <strong>10 万+</strong>
              <span>场演出</span>
            </div>
            <div>
              <strong>30 秒</strong>
              <span>完成下单</span>
            </div>
          </div>
          <p class="login-modal__art-copy">© 2026 聚票 · 演出票务平台</p>
        </div>

        <div class="login-modal__panel-body">
          <button class="login-modal__close" type="button" aria-label="关闭" @click="close">×</button>

          <form
            v-if="view === 'login'"
            class="login-modal__form"
            @submit.prevent="handleLoginSubmit"
          >
            <h2 ref="loginHeading" class="login-modal__title" tabindex="-1">欢迎回来</h2>

            <input
              ref="mobileInput"
              v-model="mobile"
              class="login-modal__input"
              type="tel"
              inputmode="numeric"
              maxlength="11"
              placeholder="请输入 11 位手机号"
              aria-label="手机号"
            />
            <input
              ref="passwordInput"
              v-model="password"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="请输入密码（6-20 位）"
              aria-label="密码"
            />
            <p v-if="loginError" class="login-modal__error" role="alert">{{ loginError }}</p>

            <button class="login-modal__submit" type="submit" :disabled="submitting">登录</button>

            <div class="login-modal__foot">
              <span
                >还没有账号？<button
                  class="login-modal__link"
                  type="button"
                  @click="switchView('register')"
                >
                  立即注册
                </button></span
              >
              <button class="login-modal__forgot" type="button">忘记密码？</button>
            </div>
          </form>

          <form v-else class="login-modal__form" @submit.prevent="handleRegisterSubmit">
            <h2 ref="registerHeading" class="login-modal__title" tabindex="-1">注册账号</h2>

            <input
              ref="regNameInput"
              v-model="regName"
              class="login-modal__input"
              type="text"
              maxlength="20"
              placeholder="请输入昵称（2-20 位）"
              aria-label="昵称"
            />
            <input
              ref="regMobileInput"
              v-model="regMobile"
              class="login-modal__input"
              type="tel"
              inputmode="numeric"
              maxlength="11"
              placeholder="请输入 11 位手机号"
              aria-label="手机号"
            />
            <div class="login-modal__code-row">
              <input
                class="login-modal__input"
                type="text"
                inputmode="numeric"
                maxlength="6"
                placeholder="请输入验证码"
                aria-label="验证码"
              />
              <button class="login-modal__code-btn" type="button">获取验证码</button>
            </div>
            <input
              ref="regPasswordInput"
              v-model="regPassword"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="6-20 位密码，需包含字母与数字"
              aria-label="密码"
            />
            <input
              ref="regConfirmInput"
              v-model="regConfirmPassword"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="请再次输入密码"
              aria-label="确认密码"
            />
            <p v-if="regError" class="login-modal__error" role="alert">{{ regError }}</p>

            <p class="login-modal__terms">
              注册即表示同意<span class="login-modal__terms-link">《用户协议》</span>与<span
                class="login-modal__terms-link"
                >《隐私政策》</span
              >
            </p>

            <button class="login-modal__submit" type="submit" :disabled="submitting">注册</button>

            <div class="login-modal__foot">
              <span
                >已有账号？<button
                  class="login-modal__link"
                  type="button"
                  @click="switchView('login')"
                >
                  返回登录
                </button></span
              >
            </div>
          </form>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped lang="scss">
.login-modal {
  position: fixed;
  inset: 0;
  z-index: 100;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--tk-space-6);
}

.login-modal__scrim {
  position: absolute;
  inset: 0;
  background: var(--tk-color-scrim);
}

.login-modal__panel {
  position: relative;
  display: grid;
  grid-template-columns: 416px minmax(0, 1fr);
  grid-template-rows: minmax(0, 1fr);
  width: min(864px, 100%);
  height: 512px;
  overflow: hidden;
  background: var(--tk-color-surface);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-auth);
}

.login-modal__art {
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
  padding: var(--tk-space-8);
  color: var(--tk-color-on-night);
  background: var(--tk-gradient-night);
}

.login-modal__art-brand {
  display: flex;
  gap: 10px;
  align-items: baseline;

  b {
    font-family: var(--tk-font-serif);
    font-size: var(--tk-font-modal-title);
    font-weight: 900;
    line-height: 1;
    letter-spacing: 3px;
  }

  span {
    color: var(--tk-color-on-night-brand);
    font-family: var(--tk-font-num);
    font-size: 9px;
    letter-spacing: 2px;
  }
}

.login-modal__art-headline {
  margin: 24px 0 0;
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-art-title);
  font-weight: 900;
  line-height: 44px;
  letter-spacing: 1.5px;
}

.login-modal__art-sub {
  margin: 8px 0 0;
  color: var(--tk-color-on-night-secondary);
  font-size: var(--tk-font-art-sub);
  font-weight: 500;
  line-height: 26px;
  letter-spacing: 0.5px;
}

.login-modal__art-desc {
  margin: 8px 0 0;
  color: var(--tk-color-on-night-muted);
  font-size: var(--tk-font-xs);
  line-height: 19px;
}

.login-modal__art-rule {
  width: 34px;
  height: 2px;
  margin-top: 22px;
  background: var(--tk-color-acid);
}

.login-modal__art-stats {
  display: flex;
  gap: 26px;
  margin-top: 18px;

  div {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  strong {
    color: var(--tk-color-acid);
    font-family: var(--tk-font-num);
    font-size: var(--tk-font-unit);
    font-weight: 700;
    letter-spacing: 0.3px;
  }

  span {
    color: var(--tk-color-on-night-secondary);
    font-size: var(--tk-font-xs);
  }
}

.login-modal__art-copy {
  margin: auto 0 0;
  color: var(--tk-color-on-night-faint);
  font-size: var(--tk-font-badge);
  letter-spacing: 0.3px;
}

.login-modal__panel-body {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding: 44px var(--tk-space-8) 26px;
}

.login-modal__close {
  position: absolute;
  top: 14px;
  right: 16px;
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  padding: 0;
  color: var(--tk-color-text-muted);
  font-size: 20px;
  line-height: 1;
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    background 0.16s,
    color 0.16s;

  &:hover {
    color: var(--tk-color-text);
    background: var(--tk-color-bg);
  }
}

.login-modal__form {
  display: flex;
  flex-direction: column;
}

.login-modal__title {
  margin: 0 0 20px;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-modal-title);
  font-weight: 900;
  line-height: 34px;
  letter-spacing: 1px;
  outline: none;
}

.login-modal__input {
  width: 100%;
  height: 40px;
  padding: 0 14px;
  color: var(--tk-color-text);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  background: var(--tk-color-field);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  outline: none;
  transition:
    border-color 0.16s,
    background 0.16s,
    box-shadow 0.16s;

  &::placeholder {
    color: var(--tk-color-text-muted);
  }

  &:focus {
    background: var(--tk-color-surface-raised);
    border-color: var(--tk-color-primary);
  }
}

.login-modal__input + .login-modal__input,
.login-modal__input + .login-modal__code-row,
.login-modal__code-row + .login-modal__input {
  margin-top: 10px;
}

.login-modal__error {
  min-height: 32px;
  margin: 10px 0 0;
  padding: 7px 12px;
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.login-modal__submit {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 42px;
  margin-top: 12px;
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-action);
  font-weight: 600;
  letter-spacing: 1px;
  background: var(--tk-color-primary);
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 0.16s;

  &:hover {
    background: var(--tk-color-primary-dark);
  }

  &:disabled {
    cursor: wait;
    opacity: 0.6;
  }
}

.login-modal__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-3);
  margin-top: 12px;
  color: var(--tk-color-ink-3);
  font-size: var(--tk-font-xs);
  line-height: 18px;
}

.login-modal__link,
.login-modal__forgot {
  padding: 0;
  color: inherit;
  font-family: inherit;
  font-size: inherit;
  line-height: inherit;
  background: none;
  border: 0;
  cursor: pointer;
  transition: color 0.16s;
}

.login-modal__link {
  color: var(--tk-color-primary);
  font-weight: 500;

  &:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
}

.login-modal__forgot:hover {
  color: var(--tk-color-primary);
}

.login-modal__code-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 124px;
  gap: 10px;
}

.login-modal__code-btn {
  height: 40px;
  padding: 0;
  color: var(--tk-color-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  background: var(--tk-color-bg);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    border-color 0.16s,
    background 0.16s;

  &:hover {
    background: var(--tk-color-selected-soft);
    border-color: var(--tk-color-primary);
  }
}

.login-modal__terms {
  margin: 12px 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-badge);
  line-height: 17px;
}

.login-modal__terms-link {
  color: var(--tk-color-primary);

  &:hover {
    text-decoration: underline;
    text-underline-offset: 2px;
  }
}

@media (max-width: 720px) {
  .login-modal__panel {
    grid-template-columns: 1fr;
    height: auto;
    max-height: calc(100vh - 48px);
    overflow-y: auto;
  }

  .login-modal__art {
    display: none;
  }

  .login-modal__panel-body {
    padding: var(--tk-space-7) var(--tk-space-6) var(--tk-space-6);
  }
}
</style>
