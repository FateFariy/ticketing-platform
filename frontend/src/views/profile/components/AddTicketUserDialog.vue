<script setup lang="ts">
import { ref } from 'vue'

import type { AddTicketUserReq } from '@/api/types/user'

import BaseFormDialog from './BaseFormDialog.vue'
import { ID_TYPE_OPTIONS, isValidIdNumber } from '../utils/profileFormat'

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

/** 姓名与证件号码的字段级提示 */
const nameError = ref('')
const numberError = ref('')

/** 表单字段，证件类型默认身份证 */
const name = ref('')
const idType = ref(1)
const idNumber = ref('')

/** 弹窗关闭动画结束后清空表单与提示 */
function reset(): void {
  name.value = ''
  idType.value = 1
  idNumber.value = ''
  nameError.value = ''
  numberError.value = ''
}

/** 校验必填项与号码格式，通过后把表单交给父级提交 */
function submit(): void {
  if (props.saving) return
  const trimmedName = name.value.trim()
  const trimmedNumber = idNumber.value.trim()
  nameError.value = trimmedName === '' ? '请输入购票人真实姓名' : ''
  numberError.value =
    trimmedNumber === ''
      ? '请输入证件号码'
      : isValidIdNumber(trimmedNumber)
        ? ''
        : '证件号码格式不正确'
  if (nameError.value || numberError.value) {
    return
  }
  emit('save', { relName: trimmedName, idType: idType.value, idNumber: trimmedNumber })
}
</script>

<template>
  <BaseFormDialog
    :model-value="props.modelValue"
    title="新增购票人"
    :saving="props.saving"
    :submit-error="props.saveError"
    submit-text="保存"
    @update:model-value="emit('update:modelValue', $event)"
    @submit="submit"
    @closed="reset"
  >
    <div class="add-dialog">
      <div class="add-dialog__field">
        <label class="add-dialog__label" for="add-name">姓名</label>
        <input
          id="add-name"
          v-model="name"
          class="add-dialog__input"
          type="text"
          placeholder="请输入购票人真实姓名"
          @input="nameError = ''"
        />
        <p v-if="nameError" class="add-dialog__error">{{ nameError }}</p>
      </div>

      <div class="add-dialog__field">
        <span class="add-dialog__label">证件类型</span>
        <div class="add-dialog__types" role="radiogroup" aria-label="证件类型">
          <button
            v-for="option in ID_TYPE_OPTIONS"
            :key="option.value"
            type="button"
            class="add-dialog__type"
            :class="{ 'is-on': idType === option.value }"
            role="radio"
            :aria-checked="idType === option.value"
            @click="idType = option.value"
          >
            {{ option.label }}
          </button>
        </div>
      </div>

      <div class="add-dialog__field">
        <label class="add-dialog__label" for="add-number">证件号码</label>
        <input
          id="add-number"
          v-model="idNumber"
          class="add-dialog__input"
          type="text"
          placeholder="请输入证件号码"
          @input="numberError = ''"
        />
        <p v-if="numberError" class="add-dialog__error">{{ numberError }}</p>
      </div>
    </div>
  </BaseFormDialog>
</template>

<style scoped lang="scss">
.add-dialog {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-5);
}

.add-dialog__field {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-2);
}

.add-dialog__label {
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  font-weight: 500;
}

.add-dialog__input {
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

.add-dialog__types {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-2);
}

.add-dialog__type {
  min-width: 96px;
  height: 36px;
  padding: 0 var(--tk-space-3);
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-pill-bg);
  border: none;
  border-radius: 18px;
  cursor: pointer;

  &.is-on {
    color: var(--tk-color-accent);
    font-weight: 500;
    background: var(--tk-color-selected-soft);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}

.add-dialog__error {
  margin: 0;
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
}
</style>
