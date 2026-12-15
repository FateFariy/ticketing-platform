<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import { BizError } from '@/api/http'
import { login as loginRequest, register as registerRequest } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import { close, loginModalState } from '@/stores/loginModal'

type AuthView = 'login' | 'register'

const router = useRouter()
const auth = useAuthStore()

const view = ref<AuthView>('login')
const submitting = ref(false)
const mobileInput = ref<HTMLInputElement | null>(null)

const mobile = ref('')
const password = ref('')
const mobileError = ref('')
const passwordError = ref('')
const loginError = ref('')

const regMobile = ref('')
const regName = ref('')
const regPassword = ref('')
const regConfirmPassword = ref('')
const regMobileError = ref('')
const regNameError = ref('')
const regPasswordError = ref('')
const regConfirmError = ref('')
const regError = ref('')

/** 切换视图只清提示，不改动已填内容 */
function switchView(next: AuthView): void {
  view.value = next
  resetErrors()
  resetRegErrors()
}

/** 关闭弹窗后复位视图并清空两态表单与提示 */
function resetModal(): void {
  view.value = 'login'
  mobile.value = ''
  password.value = ''
  regMobile.value = ''
  regName.value = ''
  regPassword.value = ''
  regConfirmPassword.value = ''
  resetErrors()
  resetRegErrors()
}

/** 清空登录态提示 */
function resetErrors(): void {
  mobileError.value = ''
  passwordError.value = ''
  loginError.value = ''
}

/** 清空注册态提示 */
function resetRegErrors(): void {
  regMobileError.value = ''
  regNameError.value = ''
  regPasswordError.value = ''
  regConfirmError.value = ''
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

/** 手机号须为 11 位数字，密码长度须在 6 至 20 位之间 */
function validateLogin(): boolean {
  resetErrors()
  if (!/^\d{11}$/.test(mobile.value.trim())) {
    mobileError.value = '请输入 11 位手机号'
  }
  if (password.value.length < 6 || password.value.length > 20) {
    passwordError.value = '密码长度需为 6 至 20 位'
  }
  return mobileError.value === '' && passwordError.value === ''
}

/** 手机号 11 位、昵称非空、密码 6 至 20 位且两次一致；验证码不参与校验 */
function validateRegister(): boolean {
  resetRegErrors()
  if (!/^\d{11}$/.test(regMobile.value.trim())) {
    regMobileError.value = '请输入 11 位手机号'
  }
  if (regName.value.trim() === '') {
    regNameError.value = '请输入昵称'
  }
  if (regPassword.value.length < 6 || regPassword.value.length > 20) {
    regPasswordError.value = '密码长度需为 6 至 20 位'
  }
  if (regConfirmPassword.value !== regPassword.value) {
    regConfirmError.value = '两次输入的密码不一致'
  }
  return (
    regMobileError.value === '' &&
    regNameError.value === '' &&
    regPasswordError.value === '' &&
    regConfirmError.value === ''
  )
}

/** 登录成功后写入双令牌、关闭弹窗并按记录路径回跳；失败只展示服务端文案 */
async function handleLoginSubmit(): Promise<void> {
  if (submitting.value || !validateLogin()) {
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
    await nextTick()
    mobileInput.value?.focus()
  } finally {
    submitting.value = false
  }
}

/** 先注册再以同一手机号与密码登录；失败保留手机号与昵称，清空密码与确认密码 */
async function handleRegisterSubmit(): Promise<void> {
  if (submitting.value || !validateRegister()) {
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
    await nextTick()
    mobileInput.value?.focus()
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
        <div class="login-modal__brand">
          <p class="login-modal__brand-name">聚票</p>
          <h2 class="login-modal__brand-title">好演出，不用抢</h2>
          <p class="login-modal__brand-subtitle">一站选座 · 安心入场</p>
          <p class="login-modal__brand-desc">实时余票 · 电子票核验 · 15 分钟占座</p>
          <div class="login-modal__stats">
            <span>10 万+ 场演出</span>
            <span>30 秒完成下单</span>
          </div>
          <p class="login-modal__copyright">© 2026 聚票 · 演出票务平台</p>
        </div>

        <button class="login-modal__close" type="button" aria-label="关闭" @click="close">×</button>

        <form
          v-if="view === 'login'"
          class="login-modal__form login-modal__form--login"
          @submit.prevent="handleLoginSubmit"
        >
          <h2 class="login-modal__title">欢迎回来</h2>

          <label class="login-modal__field login-modal__field--mobile">
            <input
              ref="mobileInput"
              v-model="mobile"
              class="login-modal__input"
              type="tel"
              inputmode="numeric"
              maxlength="11"
              placeholder="请输入 11 位手机号"
            />
            <span v-if="mobileError" class="login-modal__error">{{ mobileError }}</span>
          </label>

          <label class="login-modal__field login-modal__field--password">
            <input
              v-model="password"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="请输入密码（6-20 位）"
            />
            <span v-if="passwordError" class="login-modal__error">{{ passwordError }}</span>
          </label>

          <p v-if="loginError" class="login-modal__server-error">{{ loginError }}</p>

          <button class="login-modal__submit" type="submit" :disabled="submitting">登录</button>

          <div class="login-modal__actions">
            <p class="login-modal__signup">
              还没有账号？<button
                class="login-modal__link"
                type="button"
                @click="switchView('register')"
              >
                立即注册
              </button>
            </p>
            <button class="login-modal__forgot" type="button">忘记密码？</button>
          </div>
        </form>

        <form
          v-else
          class="login-modal__form login-modal__form--register"
          @submit.prevent="handleRegisterSubmit"
        >
          <h2 class="login-modal__title">注册账号</h2>

          <label class="login-modal__field login-modal__field--name">
            <input
              v-model="regName"
              class="login-modal__input"
              type="text"
              maxlength="20"
              placeholder="请输入昵称（2-20 位）"
            />
            <span v-if="regNameError" class="login-modal__error">{{ regNameError }}</span>
          </label>

          <label class="login-modal__field login-modal__field--mobile">
            <input
              ref="mobileInput"
              v-model="regMobile"
              class="login-modal__input"
              type="tel"
              inputmode="numeric"
              maxlength="11"
              placeholder="请输入 11 位手机号"
            />
            <span v-if="regMobileError" class="login-modal__error">{{ regMobileError }}</span>
          </label>

          <div class="login-modal__field login-modal__field--captcha">
            <div class="login-modal__captcha-row">
              <input
                class="login-modal__input"
                type="text"
                inputmode="numeric"
                maxlength="6"
                placeholder="请输入验证码"
              />
              <button class="login-modal__code-button" type="button">获取验证码</button>
            </div>
          </div>

          <label class="login-modal__field login-modal__field--password">
            <input
              v-model="regPassword"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="6-20 位密码，需包含字母与数字"
            />
            <span v-if="regPasswordError" class="login-modal__error">{{ regPasswordError }}</span>
          </label>

          <label class="login-modal__field login-modal__field--confirm">
            <input
              v-model="regConfirmPassword"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="请再次输入密码"
            />
            <span v-if="regConfirmError" class="login-modal__error">{{ regConfirmError }}</span>
          </label>

          <p class="login-modal__agreement">
            注册即表示同意<span class="login-modal__agreement-link">《用户协议》</span>与<span
              class="login-modal__agreement-link"
              >《隐私政策》</span
            >
          </p>

          <p v-if="regError" class="login-modal__server-error">{{ regError }}</p>

          <button class="login-modal__submit" type="submit" :disabled="submitting">注册</button>

          <div class="login-modal__actions">
            <p class="login-modal__signup">
              已有账号？<button
                class="login-modal__link"
                type="button"
                @click="switchView('login')"
              >
                返回登录
              </button>
            </p>
          </div>
        </form>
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
  grid-template-columns: 416px 448px;
  grid-template-rows: minmax(0, 1fr);
  width: min(864px, 100%);
  height: 512px;
  overflow: hidden;
  background: var(--tk-color-surface);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-modal);
}

.login-modal__brand {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: var(--tk-space-8);
  background: var(--tk-gradient-brand);
  color: var(--tk-color-on-brand);
}

.login-modal__brand-name {
  margin: 0;
  font-size: var(--tk-font-xl);
  font-weight: 700;
}

.login-modal__brand-title {
  margin: var(--tk-space-6) 0 0;
  font-size: 32px;
  font-weight: 700;
}

.login-modal__brand-subtitle {
  margin: var(--tk-space-4) 0 0;
  font-size: var(--tk-font-lg);
  color: var(--tk-color-on-brand-secondary);
}

.login-modal__brand-desc {
  margin: var(--tk-space-2) 0 0;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-on-brand-muted);
}

.login-modal__stats {
  display: flex;
  gap: var(--tk-space-6);
  margin-top: auto;

  span {
    font-size: var(--tk-font-md);
    font-weight: 600;
    color: var(--tk-color-on-brand);
  }
}

.login-modal__copyright {
  margin: var(--tk-space-4) 0 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-on-brand-faint);
}

.login-modal__form {
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 58px var(--tk-space-8) var(--tk-space-8);
}

.login-modal__close {
  position: absolute;
  z-index: 1;
  top: var(--tk-space-4);
  right: var(--tk-space-2);
  width: 22px;
  height: 22px;
  padding: 0;
  font-size: var(--tk-font-lg);
  line-height: 1;
  color: var(--tk-color-text-secondary);
  background: none;
  border: none;
  cursor: pointer;
}

.login-modal__title {
  height: 28px;
  margin: 0;
  font-size: 22px;
  line-height: 33px;
  font-weight: 600;
  color: var(--tk-color-text);
}

.login-modal__field {
  position: relative;
  display: flex;
  flex-direction: column;
  margin-bottom: var(--tk-space-4);
}

.login-modal__form--login .login-modal__field--mobile {
  margin-top: var(--tk-space-6);
}

.login-modal__form--login .login-modal__field--password {
  margin-bottom: var(--tk-space-4);
}

.login-modal__form--register .login-modal__title {
  height: 32px;
}

.login-modal__form--register .login-modal__field--name {
  margin-top: 20px;
}

.login-modal__form--register .login-modal__field--confirm {
  margin-bottom: var(--tk-space-4);
}

.login-modal__form--register .login-modal__input,
.login-modal__form--register .login-modal__code-button {
  height: 34px;
}

.login-modal__input {
  height: 36px;
  padding: 0 var(--tk-space-4);
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text);
  background: var(--tk-color-field);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);

  &::placeholder {
    color: var(--tk-color-text-muted);
  }

  &:focus {
    outline: 1px solid var(--tk-color-primary);
  }
}

.login-modal__captcha-row {
  display: flex;
  gap: 14px;

  .login-modal__input {
    flex: 1;
    min-width: 0;
  }
}

.login-modal__code-button {
  flex: none;
  width: 130px;
  height: 36px;
  padding: 0;
  font-size: var(--tk-font-chip);
  font-weight: 500;
  color: var(--tk-color-primary);
  background: var(--tk-color-selected-soft);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.login-modal__error {
  position: absolute;
  top: 100%;
  left: 0;
  margin-top: 2px;
  font-size: var(--tk-font-badge);
  line-height: 14px;
  color: var(--tk-color-danger);
  white-space: nowrap;
}

.login-modal__agreement {
  margin: 0 0 var(--tk-space-3);
  font-size: var(--tk-font-badge);
  line-height: 16px;
  color: var(--tk-color-text-muted);
}

.login-modal__agreement-link {
  color: var(--tk-color-primary);
}

.login-modal__server-error {
  display: flex;
  align-items: center;
  height: 30px;
  margin: 0 0 var(--tk-space-2);
  padding: 0 var(--tk-space-3);
  font-size: var(--tk-font-xs);
  color: var(--tk-color-danger);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.login-modal__submit {
  height: 38px;
  margin: 0 0 18px;
  font-size: var(--tk-font-md);
  font-weight: 500;
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:disabled {
    cursor: wait;
    opacity: 0.6;
  }
}

.login-modal__form--register .login-modal__submit {
  margin-bottom: var(--tk-space-3);
}

.login-modal__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-2);
  margin-top: 0;
}

.login-modal__signup {
  margin: 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-secondary);
}

.login-modal__link,
.login-modal__forgot {
  padding: 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-primary);
  background: none;
  border: none;
  cursor: pointer;
}

@media (max-width: 720px) {
  .login-modal__panel {
    grid-template-columns: 1fr;
    width: 100%;
  }

  .login-modal__brand {
    display: none;
  }
}
</style>
