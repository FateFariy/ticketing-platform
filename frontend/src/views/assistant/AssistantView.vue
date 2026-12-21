<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'

import AssistantSidebar from './components/AssistantSidebar.vue'
import PreferenceDialog from './components/PreferenceDialog.vue'
import { useConversations } from './composables/useConversations'
import { usePreferences } from './composables/usePreferences'

const { conversations, failed: conversationFailed, load: loadConversations } = useConversations()
const {
  preferences,
  loading: preferenceLoading,
  failed: preferenceFailed,
  count: preferenceCount,
  load: loadPreferences,
  removeMany: removeManyPreferences,
  clearAll: clearAllPreferences,
} = usePreferences()
const activeConversationId = ref<string | null>(null)
const draft = ref('')
const preferenceDialogOpen = ref(false)

const examples = [
  '这周末上海的话剧',
  '300 元以内的演出',
  '适合带孩子看的',
  '有座位图的演唱会',
] as const

const activeConversation = computed(() =>
  conversations.value.find((item) => item.id === activeConversationId.value),
)
const headerTitle = computed(() => activeConversation.value?.title ?? '')
const notice = ref('')
let noticeTimer: ReturnType<typeof setTimeout> | null = null

function showNotice(message: string): void {
  notice.value = message
  if (noticeTimer) clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => {
    notice.value = ''
  }, 1800)
}

function selectExample(text: string): void {
  draft.value = text
}

function handleNewChat(): void {
  activeConversationId.value = null
}

function handleSelectConversation(id: string): void {
  activeConversationId.value = id
}

function openPreferences(): void {
  preferenceDialogOpen.value = true
  void loadPreferences()
}

async function handleRemovePreference(id: string): Promise<void> {
  const ok = await removeManyPreferences([id])
  showNotice(ok ? '已删除该偏好' : '删除失败，请稍后重试')
}

async function handleRemoveManyPreferences(ids: string[]): Promise<void> {
  const ok = await removeManyPreferences(ids)
  showNotice(ok ? `已删除 ${ids.length} 条偏好` : '删除失败，请稍后重试')
}

async function handleClearPreferences(): Promise<void> {
  const ok = await clearAllPreferences()
  showNotice(ok ? '已清空全部偏好' : '清空失败，请稍后重试')
}

onMounted(() => {
  void loadConversations()
  void loadPreferences()
})

onUnmounted(() => {
  if (noticeTimer) clearTimeout(noticeTimer)
})
</script>

<template>
  <div class="assistant-page">
    <AssistantSidebar
      :conversations="conversations"
      :active-conversation-id="activeConversationId"
      :preference-count="preferenceCount"
      :conversation-failed="conversationFailed"
      @new-chat="handleNewChat"
      @select-conversation="handleSelectConversation"
      @open-preferences="openPreferences"
    />

    <section class="assistant-main">
      <header v-if="activeConversation" class="assistant-main__header">
        <h1>{{ headerTitle }}</h1>
        <p>已按你的偏好筛选</p>
      </header>

      <div class="assistant-main__body">
        <div v-if="!activeConversationId" class="assistant-empty">
          <h2>告诉我你想看什么</h2>
          <p>描述城市、时间、类型或预算，我来帮你挑演出</p>
          <div class="assistant-empty__examples">
            <button
              v-for="example in examples"
              :key="example"
              class="assistant-empty__example"
              type="button"
              @click="selectExample(example)"
            >
              {{ example }}
            </button>
          </div>
          <p class="assistant-empty__hint">点击示例可快速填入输入框</p>
        </div>
        <div v-else class="assistant-main__messages" aria-hidden="true"></div>
      </div>

      <footer class="assistant-composer">
        <div class="assistant-composer__row">
          <textarea
            v-model="draft"
            class="assistant-composer__input"
            rows="1"
            placeholder="描述你想看的演出，比如「上海 12 月的话剧」"
          ></textarea>
          <button class="assistant-composer__send" type="button">发送</button>
        </div>
        <p class="assistant-composer__hint">Enter 发送 · Shift+Enter 换行</p>
      </footer>
    </section>

    <PreferenceDialog
      v-model="preferenceDialogOpen"
      :preferences="preferences"
      :loading="preferenceLoading"
      :failed="preferenceFailed"
      :notice="notice"
      @remove="handleRemovePreference"
      @remove-many="handleRemoveManyPreferences"
      @clear="handleClearPreferences"
    />
  </div>
</template>

<style scoped lang="scss">
.assistant-page {
  display: grid;
  grid-template-columns: 260px minmax(0, 1fr);
  gap: var(--tk-space-6);
  height: 822px;
  max-height: calc(100vh - 70px);
  min-height: 0;
}

.assistant-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  background: var(--tk-color-panel);
  border-radius: var(--tk-radius-card);
}

.assistant-main__header {
  padding: var(--tk-space-5) var(--tk-space-6);
  border-bottom: 1px solid var(--tk-color-border);

  h1 {
    margin: 0;
    font-size: var(--tk-font-action);
    color: var(--tk-color-text);
  }

  p {
    margin: var(--tk-space-1) 0 0;
    font-size: var(--tk-font-badge);
    color: var(--tk-color-text-muted);
  }
}

.assistant-main__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.assistant-main__messages {
  min-height: 100%;
}

.assistant-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 100%;
  padding: var(--tk-space-8) var(--tk-space-6);
  text-align: center;

  h2 {
    margin: 0;
    font-size: var(--tk-font-xl);
    color: var(--tk-color-text);
  }

  > p {
    margin: var(--tk-space-3) 0 0;
    font-size: calc(var(--tk-font-sm) - 1px);
    color: var(--tk-color-text-secondary);
  }
}

.assistant-empty__examples {
  display: grid;
  grid-template-columns: repeat(2, minmax(220px, 1fr));
  column-gap: 32px;
  row-gap: var(--tk-space-3);
  width: 100%;
  max-width: 880px;
  margin-top: var(--tk-space-8);
}

.assistant-empty__example {
  height: 52px;
  padding: 0 var(--tk-space-5);
  font: inherit;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-secondary);
  text-align: left;
  background: var(--tk-color-pill-bg);
  border: 0;
  border-radius: var(--tk-radius-md);
  cursor: pointer;
  transition: background 160ms ease;

  &:hover {
    background: var(--tk-color-selected-soft);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
  }
}

.assistant-empty__hint {
  margin-top: var(--tk-space-5) !important;
  font-size: var(--tk-font-badge) !important;
  color: var(--tk-color-text-muted) !important;
}

.assistant-composer {
  padding: var(--tk-space-3) var(--tk-space-6) var(--tk-space-4);
  border-top: 1px solid var(--tk-color-border);
}

.assistant-composer__row {
  display: flex;
  gap: var(--tk-space-4);
  align-items: center;
}

.assistant-composer__input {
  flex: 1;
  min-width: 0;
  height: 48px;
  padding: 14px var(--tk-space-5);
  font: inherit;
  font-size: var(--tk-font-xs);
  line-height: 20px;
  color: var(--tk-color-text);
  background: var(--tk-color-pill-bg);
  border: 0;
  border-radius: 24px;
  outline: none;
  resize: none;

  &::placeholder {
    color: var(--tk-color-text-muted);
  }
}

.assistant-composer__send {
  flex: none;
  width: 76px;
  height: 48px;
  font: inherit;
  font-size: calc(var(--tk-font-sm) - 1px);
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);
  border: 0;
  border-radius: 24px;
  cursor: default;
}

.assistant-composer__hint {
  margin: var(--tk-space-2) 0 0;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-muted);
}

@media (max-width: 900px) {
  .assistant-page {
    grid-template-columns: minmax(0, 1fr);
    height: auto;
  }

  .assistant-sidebar {
    min-height: 320px;
  }

  .assistant-empty__examples {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
