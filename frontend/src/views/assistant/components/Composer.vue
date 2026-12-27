<script lang="ts" setup>
import {computed, ref} from 'vue'

defineOptions({name: 'AssistantComposer'})

const props = defineProps<{
  modelValue: string
  running: boolean
  requireLogin?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'send', text: string): void
  (e: 'stop'): void
  (e: 'login-required'): void
}>()

const textareaRef = ref<HTMLTextAreaElement | null>(null)
const composing = ref(false)

const text = computed({
  get: () => props.modelValue,
  set: (value: string) => emit('update:modelValue', value),
})

const canSend = computed(() => props.modelValue.trim().length > 0)

/** 提交当前输入：空白不发送，运行中禁止重复发送；未登录时保留草稿并请求唤起登录弹窗 */
function submit(): void {
  if (props.running) return
  const trimmed = props.modelValue.trim()
  if (!trimmed) return
  if (props.requireLogin) {
    emit('login-required')
    return
  }
  emit('send', trimmed)
  emit('update:modelValue', '')
}

function handleAction(): void {
  if (props.running) {
    emit('stop')
    return
  }
  submit()
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Enter' || event.shiftKey) return
  // 输入法组合态下的 Enter 用于确认候选词，不视为发送
  if (composing.value || event.isComposing) return
  event.preventDefault()
  submit()
}

function handleCompositionStart(): void {
  composing.value = true
}

function handleCompositionEnd(): void {
  composing.value = false
}

function focus(): void {
  textareaRef.value?.focus()
}

defineExpose({focus})
</script>

<template>
  <footer class="composer">
    <div class="composer__row">
      <div class="composer__input-wrap">
        <textarea
          ref="textareaRef"
          v-model="text"
          aria-label="向 AI 助手提问"
          class="composer__input"
          placeholder="描述你想看的演出，比如「上海 12 月的话剧」"
          rows="1"
          @compositionend="handleCompositionEnd"
          @compositionstart="handleCompositionStart"
          @keydown="handleKeydown"
        ></textarea>
      </div>
      <button
        :disabled="!running && !canSend"
        class="composer__send"
        type="button"
        @click="handleAction"
      >
        {{ running ? '停止' : '发送' }}
      </button>
    </div>
    <p class="composer__hint">Enter 发送 · Shift+Enter 换行</p>
  </footer>
</template>

<style lang="scss" scoped>
.composer {
  padding: var(--tk-space-3) var(--tk-space-6);
  background: var(--tk-assistant-surface);
  border-top: 1px solid var(--tk-assistant-hairline);
}

.composer__row {
  display: flex;
  gap: var(--tk-space-3);
  align-items: center;
}

.composer__input-wrap {
  display: flex;
  flex: 1;
  align-items: center;
  height: 46px;
  padding: 0 var(--tk-space-4);
  background: var(--tk-assistant-canvas);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-sm);
}

.composer__input {
  flex: 1;
  min-width: 0;
  height: 100%;
  padding: var(--tk-space-3) 0;
  font: inherit;
  font-size: var(--tk-font-chip);
  line-height: 1.55;
  color: var(--tk-assistant-ink);
  resize: none;
  background: none;
  border: 0;
  outline: none;

  &::placeholder {
    color: var(--tk-assistant-muted);
  }
}

.composer__send {
  flex: none;
  width: 84px;
  height: 46px;
  font: inherit;
  font-size: var(--tk-font-chip);
  font-weight: 600;
  color: var(--tk-assistant-on-accent);
  letter-spacing: 0.5px;
  cursor: pointer;
  background: var(--tk-assistant-accent);
  border: 0;
  border-radius: var(--tk-radius-sm);
  transition: background 0.16s;

  &:hover:not(:disabled) {
    background: var(--tk-assistant-accent-active);
  }

  &:disabled {
    color: var(--tk-assistant-muted);
    cursor: not-allowed;
    background: var(--tk-assistant-surface-card);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-assistant-accent);
    outline-offset: 2px;
  }
}

.composer__hint {
  margin: var(--tk-space-2) 0 0;
  font-size: var(--tk-font-badge);
  line-height: 1.5;
  color: var(--tk-assistant-muted);
  letter-spacing: 0.2px;
}
</style>
