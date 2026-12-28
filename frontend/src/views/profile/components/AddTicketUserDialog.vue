<script lang="ts" setup>
import {computed, ref} from 'vue'

import type {AddTicketUserReq} from '@/api/types/user'

import BaseFormDialog from './BaseFormDialog.vue'
import {ID_TYPE_OPTIONS, isValidIdNumber} from '../utils/profileFormat'

interface Props {
  modelValue: boolean
  saving: boolean
  saveError: string
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  save: [body: AddTicketUserReq]
}>()

/** 前端校验提示，与服务端失败共用底部单错误框 */
const validationError = ref('')
const displayError = computed(() => validationError.value || props.saveError)

/** 当前校验失败的字段，用于输入框错误态描边 */
const invalidField = ref<'' | 'name' | 'number'>('')

const nameInput = ref<HTMLInputElement | null>(null)
const numberInput = ref<HTMLInputElement | null>(null)

/** 表单字段，证件类型默认身份证 */
const name = ref('')
const idType = ref(1)
const idNumber = ref('')

/** 弹窗关闭动画结束后清空表单与提示 */
function reset(): void {
  name.value = ''
  idType.value = 1
  idNumber.value = ''
  validationError.value = ''
  invalidField.value = ''
}

/** 输入变化即清空校验提示与错误态 */
function clearValidation(): void {
  validationError.value = ''
  invalidField.value = ''
}

/** 校验必填项与号码格式，通过后把表单交给父级提交 */
function submit(): void {
  if (props.saving) return
  validationError.value = ''
  invalidField.value = ''
  const trimmedName = name.value.trim()
  const trimmedNumber = idNumber.value.trim()
  if (trimmedName === '') {
    validationError.value = '请输入购票人真实姓名'
    invalidField.value = 'name'
    nameInput.value?.focus()
    return
  }
  if (trimmedNumber === '') {
    validationError.value = '请输入证件号码'
    invalidField.value = 'number'
    numberInput.value?.focus()
    return
  }
  if (!isValidIdNumber(trimmedNumber)) {
    validationError.value = '证件号码格式不正确'
    invalidField.value = 'number'
    numberInput.value?.focus()
    return
  }
  emit('save', {relName: trimmedName, idType: idType.value, idNumber: trimmedNumber})
}
</script>

<template>
  <BaseFormDialog
    :error="displayError"
    :model-value="props.modelValue"
    :saving="props.saving"
    kicker="Attendee"
    submit-text="保存"
    title="新增购票人"
    @closed="reset"
    @submit="submit"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="add-dialog">
      <div class="add-dialog__group">
        <label class="add-dialog__label" for="add-name">姓名</label>
        <input
          id="add-name"
          ref="nameInput"
          v-model="name"
          :class="{ 'is-error': invalidField === 'name' }"
          class="add-dialog__field"
          placeholder="请输入购票人真实姓名"
          type="text"
          @input="clearValidation"
        />
      </div>

      <div class="add-dialog__group">
        <span class="add-dialog__label">证件类型</span>
        <div aria-label="证件类型" class="add-dialog__types" role="radiogroup">
          <button
            v-for="option in ID_TYPE_OPTIONS"
            :key="option.value"
            :aria-checked="idType === option.value"
            :class="{ 'is-on': idType === option.value }"
            class="add-dialog__type"
            role="radio"
            type="button"
            @click="idType = option.value"
          >
            {{ option.label }}
          </button>
        </div>
      </div>

      <div class="add-dialog__group">
        <label class="add-dialog__label" for="add-number">证件号码</label>
        <input
          id="add-number"
          ref="numberInput"
          v-model="idNumber"
          :class="{ 'is-error': invalidField === 'number' }"
          class="add-dialog__field"
          placeholder="请输入证件号码"
          type="text"
          @input="clearValidation"
        />
      </div>
    </div>
  </BaseFormDialog>
</template>

<style lang="scss" scoped>
.add-dialog {
  display: flex;
  flex-direction: column;
}

.add-dialog__group {
  margin-top: 14px;

  &:first-child {
    margin-top: 16px;
  }
}

.add-dialog__label {
  display: block;
  margin-bottom: 7px;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  font-weight: 600;
  letter-spacing: 0.3px;
}

.add-dialog__field {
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

.add-dialog__types {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.add-dialog__type {
  display: inline-flex;
  align-items: center;
  height: 34px;
  padding: 0 16px;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  white-space: nowrap;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 0.16s,
  border-color 0.16s,
  color 0.16s;

  &.is-on {
    color: var(--tk-color-paper);
    font-weight: 500;
    background: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}
</style>
