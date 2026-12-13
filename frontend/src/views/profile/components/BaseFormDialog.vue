<script setup lang="ts">
interface Props {
  modelValue: boolean
  title: string
  saving: boolean
  submitError: string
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
    :title="props.title"
    width="560px"
    align-center
    @update:model-value="emit('update:modelValue', $event)"
    @closed="emit('closed')"
  >
    <div class="form-dialog">
      <slot />
      <p v-if="props.submitError" class="form-dialog__error">{{ props.submitError }}</p>
    </div>

    <template #footer>
      <div class="form-dialog__footer">
        <el-button @click="close">取消</el-button>
        <el-button type="primary" :loading="props.saving" @click="submit">
          {{ props.submitText }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped lang="scss">
.form-dialog {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-5);
}

.form-dialog__error {
  margin: 0;
  padding: var(--tk-space-2) var(--tk-space-3);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.form-dialog__footer {
  display: flex;
  justify-content: flex-end;
  gap: var(--tk-space-3);
}
</style>
