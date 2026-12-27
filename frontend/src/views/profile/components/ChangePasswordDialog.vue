<script lang="ts" setup>
import {computed, ref} from 'vue'

import {updatePassword} from '@/api/user'

import BaseFormDialog from './BaseFormDialog.vue'

/** 改密失败统一文案，不回显后端错误码或字段名 */
const SUBMIT_FAILED_MESSAGE = '修改失败，请稍后重试'

const props = defineProps<{ modelValue: boolean }>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  success: []
}>()

/** 三个密码字段 */
const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')

/** 前端校验提示与服务端失败共用底部单错误框 */
const validationError = ref('')
const submitError = ref('')
const displayError = computed(() => validationError.value || submitError.value)

/** 当前校验失败的字段，用于输入框错误态描边 */
const invalidField = ref<'' | 'old' | 'new' | 'confirm'>('')

const oldInput = ref<HTMLInputElement | null>(null)
const newInput = ref<HTMLInputElement | null>(null)
const confirmInput = ref<HTMLInputElement | null>(null)

/** 提交中标记 */
const saving = ref(false)

/** 弹窗关闭动画结束后清空表单与提示 */
function reset(): void {
  oldPassword.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  validationError.value = ''
  submitError.value = ''
  invalidField.value = ''
}

/** 输入变化即清空错误提示与错误态 */
function clearError(): void {
  validationError.value = ''
  submitError.value = ''
  invalidField.value = ''
}

/** 校验原密码非空、新密码复杂度与两次输入一致，通过后提交改密 */
async function submit(): Promise<void> {
  if (saving.value) {
    return
  }
  validationError.value = ''
  submitError.value = ''
  invalidField.value = ''
  const value = newPassword.value
  if (oldPassword.value === '') {
    validationError.value = '请输入原密码'
    invalidField.value = 'old'
    oldInput.value?.focus()
    return
  }
  if (value.length < 6 || value.length > 20) {
    validationError.value = '密码长度需为 6 至 20 位'
    invalidField.value = 'new'
    newInput.value?.focus()
    return
  }
  if (!/[A-Za-z]/.test(value) || !/[0-9]/.test(value)) {
    validationError.value = '新密码需同时包含字母与数字'
    invalidField.value = 'new'
    newInput.value?.focus()
    return
  }
  if (confirmPassword.value === '') {
    validationError.value = '请再次输入新密码'
    invalidField.value = 'confirm'
    confirmInput.value?.focus()
    return
  }
  if (confirmPassword.value !== value) {
    validationError.value = '两次输入的密码不一致'
    invalidField.value = 'confirm'
    confirmInput.value?.focus()
    return
  }
  saving.value = true
  try {
    await updatePassword({oldPassword: oldPassword.value, newPassword: value})
    emit('update:modelValue', false)
    emit('success')
  } catch {
    submitError.value = SUBMIT_FAILED_MESSAGE
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseFormDialog
    :error="displayError"
    :model-value="props.modelValue"
    :saving="saving"
    kicker="Security"
    submit-text="确认修改"
    title="修改密码"
    @closed="reset"
    @submit="submit"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="password-dialog">
      <div class="password-dialog__group">
        <label class="password-dialog__label" for="pw-old">原密码</label>
        <input
          id="pw-old"
          ref="oldInput"
          v-model="oldPassword"
          :class="{ 'is-error': invalidField === 'old' }"
          autocomplete="current-password"
          class="password-dialog__field"
          placeholder="请输入当前密码"
          type="password"
          @input="clearError"
        />
      </div>

      <div class="password-dialog__group">
        <label class="password-dialog__label" for="pw-new">新密码</label>
        <input
          id="pw-new"
          ref="newInput"
          v-model="newPassword"
          :class="{ 'is-error': invalidField === 'new' }"
          autocomplete="new-password"
          class="password-dialog__field"
          placeholder="6-20 位，需包含字母与数字"
          type="password"
          @input="clearError"
        />
      </div>

      <div class="password-dialog__group">
        <label class="password-dialog__label" for="pw-confirm">确认新密码</label>
        <input
          id="pw-confirm"
          ref="confirmInput"
          v-model="confirmPassword"
          :class="{ 'is-error': invalidField === 'confirm' }"
          autocomplete="new-password"
          class="password-dialog__field"
          placeholder="请再次输入新密码"
          type="password"
          @input="clearError"
        />
      </div>
    </div>
  </BaseFormDialog>
</template>

<style lang="scss" scoped>
.password-dialog {
  display: flex;
  flex-direction: column;
}

.password-dialog__group {
  margin-top: 14px;

  &:first-child {
    margin-top: 16px;
  }
}

.password-dialog__label {
  display: block;
  margin-bottom: 7px;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  font-weight: 600;
  letter-spacing: 0.3px;
}

.password-dialog__field {
  width: 100%;
  height: 42px;
  padding: 0 14px;
  color: var(--tk-color-text);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-field);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  outline: none;
  transition: border-color 0.16s,
  background 0.16s;

  &::placeholder {
    color: var(--tk-color-text-muted);
  }

  &:focus {
    background: var(--tk-color-surface-raised);
    border-color: var(--tk-color-primary);
  }

  &.is-error {
    background: var(--tk-color-field-error-bg);
    border-color: var(--tk-color-danger);
  }
}
</style>
