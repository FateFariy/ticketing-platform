<script lang="ts" setup>
interface Props {
  modelValue: boolean
  title: string
  kicker: string
  saving: boolean
  /** 单错误框文案：前端校验与服务端失败共用 */
  error: string
  submitText: string
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  submit: []
  closed: []
}>()

function close(): void {
  emit('update:modelValue', false)
}

/** 提交中不再重复抛出 submit，与按钮 loading 形成双层把关 */
function submit(): void {
  if (props.saving) return
  emit('submit')
}
</script>

<template>
  <el-dialog
    :model-value="props.modelValue"
    :show-close="false"
    :title="props.title"
    align-center
    class="tk-form-dialog"
    width="560px"
    @closed="emit('closed')"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <template #header="{ titleId, titleClass }">
      <div class="form-dialog__head">
        <div class="form-dialog__head-main">
          <h2 :id="titleId" :class="titleClass" class="form-dialog__title">
            {{ props.title }}
          </h2>
          <div class="form-dialog__kicker">{{ props.kicker }}</div>
        </div>
        <button aria-label="关闭" class="form-dialog__close" type="button" @click="close">×</button>
      </div>
    </template>

    <div class="form-dialog">
      <slot/>
      <p v-if="props.error" class="form-dialog__error" role="alert">{{ props.error }}</p>
    </div>

    <template #footer>
      <div class="form-dialog__footer">
        <el-button class="form-dialog__cancel" @click="close">取消</el-button>
        <el-button
          :loading="props.saving"
          class="form-dialog__confirm"
          type="primary"
          @click="submit"
        >
          {{ props.submitText }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style lang="scss" scoped>
.form-dialog__head {
  display: flex;
  gap: var(--tk-space-3);
  align-items: flex-start;
  justify-content: space-between;
}

.form-dialog__head-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
  min-width: 0;
}

.form-dialog__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-modal-title);
  font-weight: 900;
  line-height: 1.25;
  letter-spacing: 1px;
}

.form-dialog__kicker {
  display: flex;
  gap: 10px;
  align-items: center;
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  letter-spacing: 2.4px;
  text-transform: uppercase;

  &::before {
    flex: none;
    width: 8px;
    height: 8px;
    content: '';
    background: var(--tk-color-primary);
  }
}

.form-dialog__close {
  display: grid;
  flex: none;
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
  transition: background 0.16s,
  color 0.16s;

  &:hover {
    color: var(--tk-color-text);
    background: var(--tk-color-bg);
  }
}

.form-dialog {
  display: flex;
  flex-direction: column;
}

.form-dialog__error {
  margin: 10px 0 0;
  padding: 8px 12px;
  color: var(--tk-color-danger);
  font-size: var(--tk-font-badge);
  line-height: 17px;
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.form-dialog__footer {
  display: flex;
  gap: 10px;
  justify-content: center;
  margin-top: 20px;
}

.form-dialog__footer .el-button {
  min-width: 120px;
  height: 40px;
  margin: 0;
  font-size: var(--tk-font-sm);
  font-weight: 600;
  border-radius: var(--tk-radius-sm);
}

.form-dialog__cancel.el-button {
  color: var(--tk-color-text-secondary);
  background: transparent;
  border-color: var(--tk-color-border);

  &:hover,
  &:focus-visible {
    color: var(--tk-color-text);
    background: var(--tk-color-surface);
    border-color: var(--tk-color-ink);
  }
}

.form-dialog__confirm.el-button--primary {
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);
  border-color: var(--tk-color-primary);

  &:hover,
  &:focus-visible {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary-dark);
    border-color: var(--tk-color-primary-dark);
  }
}
</style>

<style lang="scss">
.tk-form-dialog.el-dialog {
  padding: 22px var(--tk-space-8) var(--tk-space-6);
  background: var(--tk-color-surface);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-dialog);
}

.tk-form-dialog .el-dialog__header {
  padding: 0;
  margin: 0;
}

.tk-form-dialog .el-dialog__body {
  padding: 0;
}

.tk-form-dialog .el-dialog__footer {
  padding: 0;
}
</style>
