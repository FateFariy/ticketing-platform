<script lang="ts" setup>
import {nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'

import type {ChatMessage} from '@/api/types/assistant'

import MessageBubble from './MessageBubble.vue'

const props = defineProps<{
  messages: ChatMessage[]
  showEmpty: boolean
}>()

const emit = defineEmits<{
  (e: 'retry'): void
  (e: 'selectExample', text: string): void
}>()

const EXAMPLES = [
  '这周末上海的话剧',
  '300 元以内的演出',
  '适合带孩子看的',
  '有座位图的演唱会',
] as const

/** 距底部不超过该值视为接近底部，允许自动跟随 */
const NEAR_BOTTOM_THRESHOLD = 80

const scrollRef = ref<HTMLElement | null>(null)
const nearBottom = ref(true)

let lastMessageCount = props.messages.length
let active = true

function handleScroll(): void {
  const el = scrollRef.value
  if (!el) return
  nearBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight <= NEAR_BOTTOM_THRESHOLD
}

/** 滚到底部并恢复自动跟随 */
function scrollToBottom(): void {
  const el = scrollRef.value
  if (!el) return
  el.scrollTop = el.scrollHeight
  nearBottom.value = true
}

function followBottom(): void {
  if (!active || !nearBottom.value) return
  void nextTick(() => {
    if (!active || !nearBottom.value) return
    scrollToBottom()
  })
}

// 深度监听同时覆盖正文与执行轨迹增量，无需单独订阅过程块
watch(
  () => props.messages,
  (messages) => {
    const grew = messages.length > lastMessageCount
    const appended = messages.slice(lastMessageCount)
    lastMessageCount = messages.length
    // 用户新发起提问时始终回到底部，其余变化仅在接近底部时跟随
    if (grew && appended.some((message) => message.role === 'user')) {
      void nextTick(() => {
        if (active) scrollToBottom()
      })
      return
    }
    followBottom()
  },
  {deep: true, flush: 'post'},
)

onMounted(() => {
  void nextTick(() => {
    if (active) scrollToBottom()
  })
})

onBeforeUnmount(() => {
  active = false
})

defineExpose({scrollToBottom})
</script>

<template>
  <div v-if="showEmpty" class="message-empty">
    <div class="message-empty__inner">
      <h2>想看什么，直接说</h2>
      <p class="message-empty__sub">描述城市、时间、类型或预算，我从在售演出里挑好场次与票档。</p>
      <div aria-label="示例问题" class="message-empty__examples" role="group">
        <button
          v-for="example in EXAMPLES"
          :key="example"
          class="message-empty__example"
          type="button"
          @click="emit('selectExample', example)"
        >
          <span>{{ example }}</span>
          <svg
            aria-hidden="true"
            fill="none"
            height="16"
            stroke="currentColor"
            stroke-linecap="round"
            stroke-linejoin="round"
            stroke-width="1.8"
            viewBox="0 0 24 24"
            width="16"
          >
            <path d="M5 12h14M13 6l6 6-6 6"/>
          </svg>
        </button>
      </div>
    </div>
  </div>

  <div
    v-else
    ref="scrollRef"
    aria-label="对话消息"
    class="message-list"
    role="log"
    @scroll.passive="handleScroll"
  >
    <div class="message-list__inner">
      <MessageBubble
        v-for="message in messages"
        :key="message.id"
        :cards="message.role === 'assistant' ? message.cards : []"
        :message="message"
        @retry="emit('retry')"
      />
    </div>
  </div>
</template>

<style lang="scss" scoped>
.message-empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: center;
  min-height: 0;
  padding: 0 var(--tk-space-7);
  overflow-y: auto;
}

.message-empty__inner {
  width: 100%;
  max-width: var(--tk-assistant-reading-width);
  padding: var(--tk-space-6) 0 var(--tk-space-8);
  margin: 0 auto;
}

.message-empty h2 {
  margin: 0;
  font-family: var(--tk-font-serif);
  font-size: 32px;
  font-weight: 900;
  line-height: 1.45;
  color: var(--tk-assistant-ink);
  letter-spacing: 1px;
}

.message-empty__sub {
  max-width: 32em;
  margin: var(--tk-space-3) 0 0;
  font-size: var(--tk-font-sm);
  line-height: 1.75;
  color: var(--tk-assistant-ink-2);
}

.message-empty__examples {
  margin-top: var(--tk-space-8);
  border-top: 1px solid var(--tk-assistant-hairline);
}

.message-empty__example {
  display: flex;
  gap: var(--tk-space-4);
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 14px 4px;
  font: inherit;
  font-size: var(--tk-font-sm);
  line-height: 1.6;
  color: var(--tk-assistant-ink-2);
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-bottom: 1px solid var(--tk-assistant-hairline);
  transition: color var(--tk-assistant-motion-fast),
  padding var(--tk-assistant-motion-fast),
  background var(--tk-assistant-motion-fast);

  svg {
    flex: none;
    color: var(--tk-assistant-muted);
    transition: transform var(--tk-assistant-motion-fast),
    color var(--tk-assistant-motion-fast);
  }

  &:hover {
    padding-left: 10px;
    color: var(--tk-assistant-ink);
    background: var(--tk-color-hover-veil);
  }

  &:hover svg {
    color: var(--tk-assistant-accent);
    transform: translateX(4px);
  }

  &:active {
    background: var(--tk-assistant-surface-card);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-assistant-accent);
    outline-offset: -2px;
  }
}

.message-list {
  flex: 1;
  min-height: 0;
  padding: var(--tk-space-6) var(--tk-space-7) var(--tk-space-4);
  overflow-y: auto;
  scrollbar-color: var(--tk-color-scrollbar) transparent;
  scrollbar-width: thin;
  background: var(--tk-assistant-canvas);

  &::-webkit-scrollbar {
    width: 8px;
  }

  &::-webkit-scrollbar-track {
    background: transparent;
  }

  &::-webkit-scrollbar-thumb {
    background: var(--tk-color-scrollbar);
    border-radius: var(--tk-radius-sm);
  }

  &::-webkit-scrollbar-thumb:hover {
    background: var(--tk-color-scrollbar-hover);
  }
}

.message-list__inner {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-7);
  width: 100%;
  max-width: var(--tk-assistant-reading-width);
  min-width: 0;
  margin: 0 auto;
}

@media (prefers-reduced-motion: no-preference) {
  .message-empty__inner {
    animation: messageEmptyIn 420ms var(--tk-assistant-ease-out) both;
  }
}

@keyframes messageEmptyIn {
  from {
    opacity: 0;
    translate: 0 10px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .message-empty__example,
  .message-empty__example svg {
    transition: none;
  }
}

@media (max-width: 900px) {
  .message-empty {
    padding: 0 var(--tk-space-4);
  }

  .message-empty__inner {
    padding: var(--tk-space-5) 0 var(--tk-space-6);
  }

  .message-empty h2 {
    font-size: 26px;
  }

  .message-empty__examples {
    margin-top: var(--tk-space-6);
  }

  .message-list {
    padding: var(--tk-space-5) var(--tk-space-4) var(--tk-space-4);
    overflow-y: visible;
  }
}
</style>
