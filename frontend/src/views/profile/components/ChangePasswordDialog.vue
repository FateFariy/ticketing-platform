<script setup lang="ts">
import { ref } from 'vue'

import { updatePassword } from '@/api/user'

import BaseFormDialog from './BaseFormDialog.vue'

/** 改密失败统一文案，不回显后端错误码或字段名 */
const SUBMIT_FAILED_MESSAGE = '修改失败，请稍后重试'

const props = defineProps<{ modelValue: boolean }>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  success: []
}>()

/** 三个密码字段与对应字段级提示 */
const oldPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const oldError = ref('')
const newError = ref('')
const confirmError = ref('')

/** 整体失败提示与提交中标记 */
const submitError = ref('')
const saving = ref(false)

/** 弹窗关闭动画结束后清空表单与提示 */
function reset(): void {
  oldPassword.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  oldError.value = ''
  newError.value = ''
  confirmError.value = ''
  submitError.value = ''
}

/** 校验原密码非空、新密码复杂度与两次输入一致 */
function validate(): boolean {
  oldError.value = oldPassword.value === '' ? '请输入原密码' : ''
  const value = newPassword.value
  if (value.length < 6 || value.length > 20) {
    newError.value = '密码长度需为 6 至 20 位'
  } else if (!/[A-Za-z]/.test(value) || !/[0-9]/.test(value)) {
    newError.value = '新密码需同时包含字母与数字'
  } else {
    newError.value = ''
  }
  confirmError.value =
    confirmPassword.value === ''
      ? '请再次输入新密码'
      : confirmPassword.value === newPassword.value
        ? ''
        : '两次输入的密码不一致'
  return oldError.value === '' && newError.value === '' && confirmError.value === ''
}

/** 提交改密：成功关闭并上报，失败保留内容提示，身份由令牌上下文提供 */
async function submit(): Promise<void> {
  if (saving.value || !validate()) {
    return
  }
  saving.value = true
  submitError.value = ''
  try {
    await updatePassword({ oldPassword: oldPassword.value, newPassword: newPassword.value })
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
    :model-value="props.modelValue"
    title="修改密码"
    :saving="saving"
    :submit-error="submitError"
    submit-text="确认修改"
    @update:model-value="emit('update:modelValue', $event)"
    @submit="submit"
    @closed="reset"
  >
    <div class="password-dialog">
      <div class="password-dialog__field">
        <label class="password-dialog__label" for="pw-old">原密码</label>
        <input
          id="pw-old"
          v-model="oldPassword"
          class="password-dialog__input"
          type="password"
          autocomplete="current-password"
          placeholder="请输入当前密码"
          @input="oldError = ''"
        />
        <p v-if="oldError" class="password-dialog__error">{{ oldError }}</p>
      </div>

      <div class="password-dialog__field">
        <label class="password-dialog__label" for="pw-new">新密码</label>
        <input
          id="pw-new"
          v-model="newPassword"
          class="password-dialog__input"
          type="password"
          autocomplete="new-password"
          placeholder="6-20 位，需包含字母与数字"
          @input="newError = ''"
        />
        <p v-if="newError" class="password-dialog__error">{{ newError }}</p>
      </div>

      <div class="password-dialog__field">
        <label class="password-dialog__label" for="pw-confirm">确认新密码</label>
        <input
          id="pw-confirm"
          v-model="confirmPassword"
          class="password-dialog__input"
          type="password"
          autocomplete="new-password"
          placeholder="请再次输入新密码"
          @input="confirmError = ''"
        />
        <p v-if="confirmError" class="password-dialog__error">{{ confirmError }}</p>
      </div>
    </div>
  </BaseFormDialog>
</template>

<style scoped lang="scss">
.password-dialog {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-5);
}

.password-dialog__field {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-2);
}

.password-dialog__label {
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  font-weight: 500;
}

.password-dialog__input {
  height: 42px;
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-text);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-field);
  border: 1px solid var(--tk-color-field-border);
  border-radius: 10px;

  &::placeholder {
    color: var(--tk-color-placeholder);
  }

  &:focus {
    border-color: var(--tk-color-primary);
    outline: none;
  }
}

.password-dialog__error {
  margin: 0;
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
}
</style>
