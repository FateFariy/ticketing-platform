<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { useRouter } from 'vue-router'

import { BizError } from '@/api/http'
import { login as loginRequest } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import { close, loginModalState } from '@/stores/loginModal'

const router = useRouter()
const auth = useAuthStore()

const mobile = ref('')
const password = ref('')
const mobileError = ref('')
const passwordError = ref('')
const errorMessage = ref('')
const submitting = ref(false)
const mobileInput = ref<HTMLInputElement | null>(null)

/** 清空上一轮提示，仅保留服务端提示文案本身 */
function resetErrors(): void {
  mobileError.value = ''
  passwordError.value = ''
  errorMessage.value = ''
}

/** 手机号须为 11 位数字，密码长度须在 6 至 20 位之间 */
function validate(): boolean {
  resetErrors()
  if (!/^\d{11}$/.test(mobile.value.trim())) {
    mobileError.value = '请输入 11 位手机号'
  }
  if (password.value.length < 6 || password.value.length > 20) {
    passwordError.value = '密码长度需为 6 至 20 位'
  }
  return mobileError.value === '' && passwordError.value === ''
}

/** 登录成功后写入双令牌、关闭弹窗并按记录路径回跳；失败只展示服务端文案 */
async function handleSubmit(): Promise<void> {
  if (submitting.value || !validate()) {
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
    errorMessage.value = err instanceof BizError ? err.message : '登录失败，请稍后重试'
    password.value = ''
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
      aria-label="登录"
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

        <form class="login-modal__form" @submit.prevent="handleSubmit">
          <button class="login-modal__close" type="button" aria-label="关闭" @click="close">×</button>
          <h2 class="login-modal__title">欢迎回来</h2>

          <label class="login-modal__field">
            <span class="login-modal__label">手机号</span>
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

          <label class="login-modal__field">
            <span class="login-modal__label">密码</span>
            <input
              v-model="password"
              class="login-modal__input"
              type="password"
              maxlength="20"
              placeholder="请输入密码（6-20 位）"
            />
            <span v-if="passwordError" class="login-modal__error">{{ passwordError }}</span>
          </label>

          <p v-if="errorMessage" class="login-modal__server-error">{{ errorMessage }}</p>

          <button class="login-modal__submit" type="submit" :disabled="submitting">登录</button>

          <div class="login-modal__actions">
            <p class="login-modal__signup">
              还没有账号？<button class="login-modal__link" type="button">立即注册</button>
            </p>
            <button class="login-modal__forgot" type="button">忘记密码？</button>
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
  width: min(864px, 100%);
  min-height: 512px;
  overflow: hidden;
  background: var(--tk-color-surface);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-modal);
}

.login-modal__brand {
  display: flex;
  flex-direction: column;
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
  padding: var(--tk-space-8);
}

.login-modal__close {
  position: absolute;
  top: var(--tk-space-4);
  right: var(--tk-space-4);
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
  margin: 0 0 var(--tk-space-8);
  font-size: var(--tk-font-lg);
  font-weight: 600;
  color: var(--tk-color-text);
}

.login-modal__field {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-2);
  margin-bottom: var(--tk-space-5);
}

.login-modal__label {
  font-size: var(--tk-font-xs);
  font-weight: 500;
  color: var(--tk-color-text-secondary);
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

.login-modal__error {
  font-size: var(--tk-font-xs);
  color: var(--tk-color-danger);
}

.login-modal__server-error {
  margin: 0 0 var(--tk-space-3);
  padding: var(--tk-space-2) var(--tk-space-3);
  font-size: var(--tk-font-xs);
  color: var(--tk-color-danger);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.login-modal__submit {
  height: 38px;
  margin-top: var(--tk-space-1);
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

.login-modal__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-2);
  margin-top: var(--tk-space-3);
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
