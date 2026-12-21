<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from 'vue'

import { useStaggerReveal } from '@/composables/useStaggerReveal'

import type { ConversationView } from '../types.ts'

const props = defineProps<{
  conversations: ConversationView[]
  activeConversationId: string | null
  preferenceCount: number
  conversationFailed: boolean
}>()

const emit = defineEmits<{
  (e: 'new-chat'): void
  (e: 'select-conversation', id: string): void
  (e: 'open-preferences'): void
}>()

const listRef = ref<HTMLElement | null>(null)
const hasMore = ref(false)

/** 会话列表首屏错峰入场 */
useStaggerReveal(listRef, () => props.conversations.length)

function updateFade(): void {
  const list = listRef.value
  if (!list) return
  hasMore.value = list.scrollTop + list.clientHeight < list.scrollHeight - 2
}

watch(
  () => props.conversations,
  async () => {
    await nextTick()
    updateFade()
  },
)

onMounted(updateFade)
</script>

<template>
  <aside class="assistant-sidebar">
    <div class="assistant-sidebar__brand">
      <span class="assistant-sidebar__mark">AI</span>
      <div>
        <div class="assistant-sidebar__name">AI 演出助手</div>
      </div>
    </div>

    <button class="side-action" type="button" @click="emit('new-chat')">
      <svg class="side-action__icon" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <rect x="3.5" y="4.5" width="17" height="15" rx="2.5" />
        <path d="M12 9v6M9 12h6" />
      </svg>
      <span>新建对话</span>
    </button>

    <button class="side-action" type="button" @click="emit('open-preferences')">
      <svg class="side-action__icon" viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M4 7h16M4 12h16M4 17h16" />
        <circle cx="9" cy="7" r="2" fill="var(--tk-color-panel)" />
        <circle cx="15" cy="12" r="2" fill="var(--tk-color-panel)" />
        <circle cx="8" cy="17" r="2" fill="var(--tk-color-panel)" />
      </svg>
      <span>我的偏好</span>
      <span class="side-action__meta">{{ preferenceCount > 0 ? `${preferenceCount} 项` : '暂无' }} ›</span>
    </button>

    <div class="assistant-sidebar__divider"></div>
    <div class="assistant-sidebar__section-title">最近对话</div>

    <div class="conversation-wrap" :class="{ 'has-more': hasMore }">
      <div ref="listRef" class="conversation-list" @scroll.passive="updateFade">
        <p v-if="conversationFailed" class="conversation-list__empty">
          会话加载失败<br />
          请稍后刷新重试
        </p>
        <p v-else-if="!conversations.length" class="conversation-list__empty">
          还没有对话<br />
          随便问点什么，对话会保存在这里
        </p>
        <button
          v-for="item in conversations"
          :key="item.id"
          class="conversation-item"
          :class="{ 'is-active': item.id === activeConversationId }"
          type="button"
          :aria-current="item.id === activeConversationId ? 'true' : undefined"
          @click="emit('select-conversation', item.id)"
        >
          <span class="conversation-item__title">{{ item.title }}</span>
          <span class="conversation-item__meta">{{ item.meta }}</span>
        </button>
      </div>
    </div>

    <div class="assistant-sidebar__tip">
      <div class="assistant-sidebar__tip-title">小贴士</div>
      <p>说清城市、时间与预算，<br />我会更快找到合适的演出。</p>
    </div>
  </aside>
</template>

<style scoped lang="scss">
.assistant-sidebar {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: var(--tk-space-5) var(--tk-space-6);
  background: var(--tk-color-panel);
  border-radius: var(--tk-radius-card);
}

.assistant-sidebar__brand {
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  margin-bottom: var(--tk-space-5);
}

.assistant-sidebar__mark {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  font-size: var(--tk-font-xs);
  font-weight: 700;
  color: var(--tk-color-primary);
  background: var(--tk-color-selected-soft);
  border-radius: 50%;
}

.assistant-sidebar__name {
  font-size: var(--tk-font-action);
  font-weight: 700;
  color: var(--tk-color-text);
}

.side-action + .side-action {
  margin-top: var(--tk-space-2);
}

.side-action {
  display: flex;
  align-items: center;
  gap: var(--tk-space-2);
  width: 100%;
  height: 36px;
  padding: 0 var(--tk-space-2);
  font: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  color: var(--tk-color-text);
  text-align: left;
  background: transparent;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 160ms ease;

  &:hover {
    background: var(--tk-color-pill-bg);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
  }
}

.side-action__icon {
  flex: none;
  color: var(--tk-color-primary);
}

.side-action__meta {
  margin-left: auto;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-muted);
}

.assistant-sidebar__divider {
  height: 1px;
  margin: 36px 0 var(--tk-space-4);
  background: var(--tk-color-border);
}

.assistant-sidebar__section-title {
  margin-bottom: var(--tk-space-2);
  font-size: var(--tk-font-badge);
  font-weight: 400;
  color: var(--tk-color-text-muted);
}

.conversation-wrap {
  position: relative;
  flex: 1;
  min-height: 0;
}

.conversation-wrap::after {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 32px;
  background: linear-gradient(to top, var(--tk-color-panel) 0%, transparent 100%);
  content: '';
  opacity: 0;
  pointer-events: none;
  transition: opacity 160ms ease;
}

.conversation-wrap.has-more::after {
  opacity: 1;
}

.conversation-list {
  height: 100%;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.conversation-list::-webkit-scrollbar {
  display: none;
}

.conversation-list__empty {
  margin: var(--tk-space-6) 0;
  font-size: var(--tk-font-xs);
  line-height: 1.7;
  color: var(--tk-color-text-muted);
  text-align: center;
}

.conversation-item {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-1);
  width: 100%;
  min-height: 56px;
  margin-bottom: var(--tk-space-2);
  padding: var(--tk-space-2) var(--tk-space-3);
  font: inherit;
  text-align: left;
  background: transparent;
  border: 0;
  border-radius: var(--tk-radius-md);
  cursor: pointer;
  transition: background 160ms ease;

  &:hover {
    background: var(--tk-color-pill-bg);
  }

  &.is-active {
    background: var(--tk-color-selected-soft);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
  }
}

.conversation-item__title {
  overflow: hidden;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conversation-item.is-active .conversation-item__title {
  font-weight: 500;
  color: var(--tk-color-text);
}

.conversation-item__meta {
  overflow: hidden;
  font-size: calc(var(--tk-font-badge) - 1px);
  color: var(--tk-color-text-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.assistant-sidebar__tip {
  min-height: 100px;
  padding: var(--tk-space-3);
  margin-top: var(--tk-space-4);
  background: var(--tk-color-field);
  border-radius: var(--tk-radius-md);
}

.assistant-sidebar__tip-title {
  font-size: var(--tk-font-xs);
  font-weight: 500;
  color: var(--tk-color-text);
}

.assistant-sidebar__tip p {
  margin: var(--tk-space-2) 0 0;
  font-size: var(--tk-font-badge);
  line-height: 1.7;
  color: var(--tk-color-text-secondary);
}
</style>
