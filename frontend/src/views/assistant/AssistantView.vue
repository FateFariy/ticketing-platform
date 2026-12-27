<script lang="ts" setup>
import {computed, onMounted, onUnmounted, ref, watch} from 'vue'

import {useAssistantStore} from '@/stores/assistant'
import {useAuthStore} from '@/stores/auth'
import {open as openLoginModal} from '@/stores/loginModal'

import AssistantSidebar from './components/AssistantSidebar.vue'
import Composer from './components/Composer.vue'
import MessageList from './components/MessageList.vue'
import PreferenceDialog from './components/PreferenceDialog.vue'
import {usePreferences} from './composables/usePreferences'

const assistant = useAssistantStore()
const auth = useAuthStore()
const {
  preferences,
  loading: preferenceLoading,
  failed: preferenceFailed,
  count: preferenceCount,
  load: loadPreferences,
  removeMany: removeManyPreferences,
  clearAll: clearAllPreferences,
  reset: resetPreferences,
} = usePreferences()
const draft = ref('')
const composerRef = ref<{ focus: () => void } | null>(null)
const preferenceDialogOpen = ref(false)

/** 历史为空、无进行中运行且无恢复分段时展示空态引导 */
const showEmpty = computed(() => assistant.messages.length === 0 && !assistant.running)

const headerTitle = 'AI 助手'
const headerSubtitle = '历史自动接续 · 城市、时间与预算只在本次对话生效'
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
  composerRef.value?.focus()
}

function handleSend(text: string): void {
  if (!auth.isLoggedIn) {
    openLoginModal()
    return
  }
  assistant.send(text)
}

function handleStop(): void {
  assistant.stop()
}

function handleRetry(): void {
  assistant.retry()
}

function openPreferences(): void {
  if (!auth.isLoggedIn) {
    openLoginModal()
    return
  }
  preferenceDialogOpen.value = true
  // 已有数据直接展示；仅首次加载失败且无数据时借再次打开重试
  if (preferenceFailed.value && preferences.value.length === 0) void loadPreferences()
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

// 本轮收口且调用过记忆工具后刷新偏好列表与侧栏计数
watch(
  () => assistant.preferencesRevision,
  () => {
    if (auth.isLoggedIn) void loadPreferences()
  },
)

// 同页重新登录后按新用户重新回填历史与偏好，避免沿用上一用户的数据
watch(
  () => auth.userId,
  (userId) => {
    if (userId && userId !== '0') {
      void assistant.hydrate()
      void loadPreferences()
    }
  },
)

// 登出后关闭偏好弹窗并清空本地偏好态，避免残留上一用户数据
watch(
  () => auth.isLoggedIn,
  (loggedIn) => {
    if (!loggedIn) {
      preferenceDialogOpen.value = false
      resetPreferences()
    }
  },
)

onMounted(() => {
  if (!auth.isLoggedIn) return
  void assistant.hydrate()
  void loadPreferences()
})

onUnmounted(() => {
  if (noticeTimer) clearTimeout(noticeTimer)
})
</script>

<template>
  <div class="assistant-page">
    <AssistantSidebar :preference-count="preferenceCount" @open-preferences="openPreferences"/>

    <section aria-label="AI 对话" class="assistant-main">
      <header class="assistant-main__header">
        <div>
          <h1>{{ headerTitle }}</h1>
          <p>{{ headerSubtitle }}</p>
        </div>
      </header>

      <MessageList
        :messages="assistant.messages"
        :show-empty="showEmpty"
        @retry="handleRetry"
        @select-example="selectExample"
      />

      <Composer
        ref="composerRef"
        v-model="draft"
        :require-login="!auth.isLoggedIn"
        :running="assistant.running"
        @send="handleSend"
        @stop="handleStop"
        @login-required="openLoginModal"
      />
    </section>

    <PreferenceDialog
      v-model="preferenceDialogOpen"
      :failed="preferenceFailed"
      :loading="preferenceLoading"
      :notice="notice"
      :preferences="preferences"
      @clear="handleClearPreferences"
      @remove="handleRemovePreference"
      @remove-many="handleRemoveManyPreferences"
    />
  </div>
</template>

<style lang="scss" scoped>
.assistant-page {
  display: grid;
  grid-template-columns: var(--tk-assistant-sidebar-width) minmax(0, 1fr);
  gap: var(--tk-space-6);
  align-items: stretch;
  height: calc(100vh - var(--tk-header-height) - var(--tk-space-5) - var(--tk-space-7));
  min-height: 600px;
}

.assistant-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--tk-assistant-canvas);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-card);
  box-shadow: var(--tk-assistant-shadow-panel);
}

.assistant-main__header {
  padding: 18px var(--tk-space-7) 14px;
  background: var(--tk-assistant-canvas);
  border-bottom: 1px solid var(--tk-assistant-hairline);

  h1 {
    margin: 0;
    font-family: var(--tk-font-serif);
    font-size: 20px;
    font-weight: 900;
    line-height: 28px;
    color: var(--tk-assistant-ink);
    letter-spacing: 0.8px;
  }

  p {
    margin: 2px 0 0;
    font-size: var(--tk-font-badge);
    line-height: 17px;
    color: var(--tk-assistant-muted);
    letter-spacing: 0.2px;
  }
}

@media (max-width: 900px) {
  .assistant-page {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--tk-space-3);
    height: auto;
    min-height: 0;
  }

  .assistant-main {
    min-height: calc(100vh - var(--tk-header-height) - var(--tk-space-5));
    overflow: visible;
  }

  .assistant-main__header {
    padding: 14px var(--tk-space-4) 12px;
  }
}
</style>
