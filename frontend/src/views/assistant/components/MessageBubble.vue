<script lang="ts" setup>
import {computed} from 'vue'

import type {
  AssistantChatMessage,
  ChatMessage,
  RunProgramCard,
  UserChatMessage,
} from '@/api/types/assistant'

import ExecutionTraceBlock from './ExecutionTraceBlock.vue'
import MessageSegments from './MessageSegments.vue'

const props = defineProps<{
  message: ChatMessage
  cards: RunProgramCard[]
}>()

const emit = defineEmits<{
  (e: 'retry'): void
}>()

const userMessage = computed<UserChatMessage | null>(() =>
  props.message.role === 'user' ? props.message : null,
)

const assistantMessage = computed<AssistantChatMessage | null>(() =>
  props.message.role === 'assistant' ? props.message : null,
)

// 仅有整段文本而未带分段时兜底展示，避免正文丢失
const leanText = computed(() => {
  const message = assistantMessage.value
  if (!message || message.segments.length > 0) return ''
  return message.text
})

const errorText = computed(() => {
  const message = assistantMessage.value
  if (!message) return ''
  return message.errorMessage.trim() || '回答失败，请稍后重试'
})
</script>

<template>
  <article v-if="userMessage" aria-label="你的消息" class="message-bubble message-bubble--user">
    <p class="message-bubble__user-text">{{ userMessage.text }}</p>
  </article>

  <article
    v-else-if="assistantMessage"
    aria-label="AI 助手消息"
    class="message-bubble message-bubble--assistant"
  >
    <ExecutionTraceBlock
      :status="assistantMessage.status"
      :trace="assistantMessage.executionTrace"
    />

    <p v-if="leanText" class="message-bubble__text">{{ leanText }}</p>
    <MessageSegments
      :allow-fallback="assistantMessage.status !== 'streaming'"
      :cards="cards"
      :segments="assistantMessage.segments"
    />

    <p v-if="assistantMessage.status === 'stopped'" class="message-bubble__stopped">已停止</p>

    <div v-if="assistantMessage.status === 'error'" class="message-bubble__error" role="alert">
      <p class="message-bubble__error-text">{{ errorText }}</p>
      <button class="message-bubble__retry" type="button" @click="emit('retry')">重试</button>
    </div>
  </article>
</template>

<style lang="scss" scoped>
.message-bubble {
  width: 100%;
  min-width: 0;
}

.message-bubble--user {
  display: flex;
  justify-content: flex-end;
}

.message-bubble--assistant {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-3);
  align-items: flex-start;
}

.message-bubble__user-text {
  max-width: 82%;
  padding: 10px var(--tk-space-4);
  margin: 0;
  font-size: var(--tk-font-sm);
  line-height: 1.65;
  color: var(--tk-assistant-ink);
  white-space: pre-wrap;
  word-break: break-word;
  background: var(--tk-assistant-surface-card);
  border-radius: var(--tk-radius-md);
}

.message-bubble__text {
  margin: 0;
  font-size: 15px;
  line-height: 1.8;
  color: var(--tk-assistant-ink);
  letter-spacing: 0.1px;
  white-space: pre-wrap;
  word-break: break-word;
}

.message-bubble__stopped {
  margin: 0;
  font-size: var(--tk-font-xs);
  line-height: 1.5;
  color: var(--tk-assistant-muted);
}

.message-bubble__error {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-2);
  align-items: center;
  width: 100%;
  padding: 10px var(--tk-space-3);
  background: var(--tk-color-danger-soft);
  border: 1px solid var(--tk-color-danger-border);
  border-radius: var(--tk-radius-sm);
}

.message-bubble__error-text {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: var(--tk-font-sm);
  line-height: 1.55;
  color: var(--tk-color-danger);
  white-space: pre-wrap;
  word-break: break-word;
}

.message-bubble__retry {
  flex: none;
  padding: 5px var(--tk-space-3);
  font: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 600;
  color: var(--tk-color-danger);
  cursor: pointer;
  background: var(--tk-assistant-canvas);
  border: 1px solid var(--tk-color-danger);
  border-radius: var(--tk-radius-sm);
  transition: color var(--tk-assistant-motion-fast),
  background var(--tk-assistant-motion-fast);

  &:hover {
    color: var(--tk-assistant-on-accent);
    background: var(--tk-color-danger);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-danger);
    outline-offset: 2px;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .message-bubble {
    animation: messageIn 260ms var(--tk-assistant-ease-out) both;
  }
}

@keyframes messageIn {
  from {
    opacity: 0;
    translate: 0 6px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .message-bubble__retry {
    transition: none;
  }
}

@media (max-width: 900px) {
  .message-bubble__user-text {
    max-width: 88%;
  }

  .message-bubble__text {
    font-size: var(--tk-font-sm);
  }
}
</style>
