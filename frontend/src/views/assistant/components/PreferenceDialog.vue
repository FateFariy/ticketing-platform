<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'

import type { PreferenceView } from '../types.ts'

const props = defineProps<{
  modelValue: boolean
  preferences: PreferenceView[]
  loading: boolean
  failed: boolean
  notice: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'remove', id: string): void
  (e: 'removeMany', ids: string[]): void
  (e: 'clear'): void
}>()

const closeButton = ref<HTMLButtonElement | null>(null)
const confirmingId = ref<string | null>(null)
const clearArmed = ref(false)
const selectedIds = ref<string[]>([])
const batchArmed = ref(false)
const allSelected = computed(() => props.preferences.length > 0 && selectedIds.value.length === props.preferences.length)
let lastTrigger: HTMLElement | null = null
let clearTimer: ReturnType<typeof setTimeout> | null = null
let batchTimer: ReturnType<typeof setTimeout> | null = null

function close(): void {
  emit('update:modelValue', false)
}

function askRemove(id: string): void {
  confirmingId.value = id
}

function cancelRemove(): void {
  confirmingId.value = null
}

function confirmRemove(id: string): void {
  emit('remove', id)
  confirmingId.value = null
}

function handleClear(): void {
  if (clearArmed.value) {
    emit('clear')
    clearArmed.value = false
    if (clearTimer) clearTimeout(clearTimer)
    return
  }
  clearArmed.value = true
  clearTimer = setTimeout(() => {
    clearArmed.value = false
  }, 3000)
}

function toggleSelect(id: string): void {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((item) => item !== id)
    : [...selectedIds.value, id]
  batchArmed.value = false
  if (batchTimer) clearTimeout(batchTimer)
}

function toggleAll(): void {
  selectedIds.value = allSelected.value ? [] : props.preferences.map((item) => item.id)
  batchArmed.value = false
  if (batchTimer) clearTimeout(batchTimer)
}

function handleBatchRemove(): void {
  if (!selectedIds.value.length) return
  if (batchArmed.value) {
    emit('removeMany', [...selectedIds.value])
    selectedIds.value = []
    batchArmed.value = false
    if (batchTimer) clearTimeout(batchTimer)
    return
  }
  batchArmed.value = true
  batchTimer = setTimeout(() => {
    batchArmed.value = false
  }, 3000)
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.modelValue) close()
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      lastTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
      void nextTick(() => closeButton.value?.focus())
      return
    }
    lastTrigger?.focus()
    lastTrigger = null
    clearArmed.value = false
    selectedIds.value = []
    batchArmed.value = false
    if (clearTimer) clearTimeout(clearTimer)
    if (batchTimer) clearTimeout(batchTimer)
  },
)

onMounted(() => document.addEventListener('keydown', handleKeydown))
onUnmounted(() => {
  document.removeEventListener('keydown', handleKeydown)
  if (clearTimer) clearTimeout(clearTimer)
  if (batchTimer) clearTimeout(batchTimer)
})
</script>

<template>
  <div v-if="modelValue" class="pref-layer" role="dialog" aria-modal="true" aria-labelledby="pref-title">
    <div class="pref-scrim" @click="close"></div>
    <div class="pref-dialog">
      <div class="pref-head">
        <div>
          <div id="pref-title" class="pref-title">偏好管理</div>
          <div class="pref-subtitle">只保存类型、场馆与艺人的喜好，可随时查看与删除</div>
        </div>
        <button ref="closeButton" class="pref-icon-btn" type="button" aria-label="关闭偏好管理" @click="close">
          <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>

      <div class="pref-body">
        <div class="pref-section-head">
          <span class="pref-section-title">长期偏好</span>
          <span class="pref-section-meta">{{ preferences.length }} 项</span>
          <label v-if="preferences.length" class="pref-select-all">
            <input type="checkbox" :checked="allSelected" @change="toggleAll" />
            全选
          </label>
        </div>

        <div class="pref-list">
          <p v-if="failed" class="pref-empty">偏好加载失败，请稍后重试</p>
          <p v-else-if="loading" class="pref-empty">加载中...</p>
          <p v-else-if="!preferences.length" class="pref-empty">还没有长期偏好，聊过几次后我会在这里显示。</p>
          <div
            v-for="item in preferences"
            :key="item.id"
            class="pref-row"
            :class="{ 'is-confirming': confirmingId === item.id, 'is-selected': selectedIds.includes(item.id) }"
          >
            <input
              class="pref-check"
              type="checkbox"
              :checked="selectedIds.includes(item.id)"
              :aria-label="`选择偏好：${item.value}`"
              @change="toggleSelect(item.id)"
            />
            <span class="pref-badge" :class="item.polarity === 'avoid' ? 'pref-badge--avoid' : 'pref-badge--prefer'">
              {{ item.polarity === 'avoid' ? '避开' : '喜欢' }}
            </span>
            <div class="pref-row__text">
              <div class="pref-row__value">
                <span class="pref-dim">{{ item.dimension }}</span>{{ item.value }}
              </div>
              <div class="pref-row__quote" :title="item.quote">你说过：「{{ item.quote }}」</div>
            </div>
            <div class="pref-row__right">
              <span class="pref-row__when">{{ item.time }}</span>
              <button class="pref-del" type="button" :aria-label="`删除偏好：${item.value}`" @click="askRemove(item.id)">
                <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5" />
                </svg>
              </button>
            </div>
            <div class="pref-row__confirm">
              <span>删除这条偏好？</span>
              <button type="button" @click="cancelRemove">取消</button>
              <button type="button" class="is-danger" @click="confirmRemove(item.id)">删除</button>
            </div>
          </div>
        </div>

        <div class="pref-batch-bar">
          <span v-if="selectedIds.length" class="pref-batch-count">已选 {{ selectedIds.length }} 项</span>
          <button
            v-if="selectedIds.length"
            class="pref-batch-del"
            type="button"
            @click="handleBatchRemove"
          >
            {{ batchArmed ? '再点一次确认删除' : '删除所选' }}
          </button>
          <button class="pref-clear" type="button" @click="handleClear">
            {{ clearArmed ? '再点一次确认清空全部' : '清空全部偏好' }}
          </button>
        </div>
        <p class="pref-hint">删除后立即生效，下一轮推荐不再使用该偏好。</p>
      </div>

      <div class="pref-foot">
        <span>偏好仅用于推荐排序，不涉及订单或支付</span>
      </div>
    </div>
    <div class="pref-toast" :class="{ 'is-on': notice }" role="status" aria-live="polite">
      {{ notice }}
    </div>
  </div>
</template>

<style scoped lang="scss">
.pref-layer {
  position: fixed;
  inset: 0;
  z-index: 100;
}

.pref-scrim {
  position: absolute;
  inset: 0;
  background: var(--tk-color-scrim);
}

.pref-dialog {
  position: absolute;
  top: 50%;
  left: 50%;
  display: flex;
  flex-direction: column;
  width: min(680px, calc(100vw - 48px));
  max-height: min(636px, calc(100vh - 96px));
  overflow: hidden;
  background: var(--tk-color-panel);
  border-radius: var(--tk-radius-card);
  box-shadow: var(--tk-shadow-panel);
  transform: translate(-50%, -50%);
}

.pref-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: var(--tk-space-6) var(--tk-space-7) var(--tk-space-5);
  border-bottom: 1px solid var(--tk-color-border);
}

.pref-title {
  font-size: var(--tk-font-lg);
  font-weight: 700;
  color: var(--tk-color-text);
}

.pref-subtitle {
  margin-top: var(--tk-space-1);
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-secondary);
}

.pref-icon-btn {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-pill-bg);
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.pref-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  padding: var(--tk-space-5) var(--tk-space-7);
}

.pref-section-head {
  display: flex;
  align-items: baseline;
  gap: var(--tk-space-2);
}

.pref-section-title {
  font-size: calc(var(--tk-font-sm) - 1px);
  font-weight: 600;
  color: var(--tk-color-text);
}

.pref-section-meta {
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-muted);
}

.pref-select-all {
  display: inline-flex;
  align-items: center;
  gap: var(--tk-space-1);
  margin-left: auto;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-secondary);
  cursor: pointer;
}

.pref-select-all input,
.pref-check {
  width: 15px;
  height: 15px;
  margin: 0;
  accent-color: var(--tk-color-primary);
  cursor: pointer;
}

.pref-row.is-selected {
  border-color: var(--tk-color-primary-light);
  background: var(--tk-color-selected-soft);
}

.pref-list {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-2);
  min-height: 0;
  margin-top: var(--tk-space-3);
  overflow-y: auto;
  padding-right: var(--tk-space-1);
  scrollbar-color: var(--tk-color-primary-light) var(--tk-color-divider);
  scrollbar-width: thin;
}

.pref-list::-webkit-scrollbar {
  width: 10px;
}

.pref-list::-webkit-scrollbar-track {
  margin: 4px 0;
  background: var(--tk-color-divider);
  border-radius: 999px;
}

.pref-list::-webkit-scrollbar-thumb {
  background: var(--tk-color-primary-light);
  background-clip: padding-box;
  border: 2px solid var(--tk-color-divider);
  border-radius: 999px;
}

.pref-list::-webkit-scrollbar-thumb:hover {
  background: var(--tk-color-primary);
}

.pref-empty {
  padding: var(--tk-space-8) 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-muted);
  text-align: center;
}

.pref-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  min-height: 68px;
  padding: var(--tk-space-2) var(--tk-space-3);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
}

.pref-row__confirm {
  position: absolute;
  inset: 0;
  display: none;
  align-items: center;
  justify-content: flex-end;
  gap: var(--tk-space-2);
  padding: 0 var(--tk-space-3);
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-surface);
  border-radius: var(--tk-radius-md);
}

.pref-row.is-confirming .pref-row__confirm {
  display: flex;
}

.pref-row__confirm button {
  padding: 5px var(--tk-space-2);
  font: inherit;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.pref-row__confirm button.is-danger {
  color: var(--tk-color-on-primary);
  background: var(--tk-color-danger);
  border-color: var(--tk-color-danger);
}

.pref-badge {
  flex: none;
  padding: 3px var(--tk-space-2);
  font-size: calc(var(--tk-font-badge) - 1px);
  font-weight: 600;
  border-radius: 10px;
}

.pref-badge--prefer {
  color: var(--tk-color-accent);
  background: var(--tk-color-selected-soft);
}

.pref-badge--avoid {
  color: var(--tk-color-danger);
  background: var(--tk-color-danger-soft);
}

.pref-row__text {
  min-width: 0;
}

.pref-row__value {
  font-size: calc(var(--tk-font-sm) - 1px);
  font-weight: 600;
  color: var(--tk-color-text);
}

.pref-dim {
  margin-right: var(--tk-space-2);
  font-size: calc(var(--tk-font-badge) - 1px);
  font-weight: 400;
  color: var(--tk-color-text-muted);
}

.pref-row__quote {
  overflow: hidden;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pref-row__right {
  display: flex;
  flex: none;
  align-items: center;
  gap: var(--tk-space-2);
  margin-left: auto;
}

.pref-row__when {
  font-size: calc(var(--tk-font-badge) - 1px);
  color: var(--tk-color-text-muted);
}

.pref-del {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  color: var(--tk-color-text-muted);
  background: transparent;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.pref-del:hover {
  color: var(--tk-color-danger);
  background: var(--tk-color-danger-soft);
}

.pref-batch-bar {
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  margin-top: var(--tk-space-3);
}

.pref-batch-count {
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-secondary);
}

.pref-batch-del {
  padding: 5px var(--tk-space-2);
  font: inherit;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-on-primary);
  background: var(--tk-color-danger);
  border: 1px solid var(--tk-color-danger);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.pref-clear {
  padding: 0;
  font: inherit;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-danger);
  background: none;
  border: 0;
  cursor: pointer;
}

.pref-hint {
  margin: var(--tk-space-2) 0 0;
  font-size: calc(var(--tk-font-badge) - 1px);
  color: var(--tk-color-text-secondary);
}

.pref-foot {
  padding: var(--tk-space-3) var(--tk-space-7);
  background: var(--tk-color-surface);
  border-top: 1px solid var(--tk-color-border);
}

.pref-foot span {
  font-size: var(--tk-font-badge);
  color: var(--tk-color-text-muted);
}

.pref-toast {
  position: absolute;
  bottom: var(--tk-space-10);
  left: 50%;
  z-index: 110;
  padding: 9px var(--tk-space-5);
  font-size: var(--tk-font-xs);
  color: var(--tk-color-on-primary);
  background: var(--tk-color-text);
  border-radius: 20px;
  opacity: 0;
  pointer-events: none;
  transform: translateX(-50%) translateY(6px);
  transition: opacity 180ms ease, transform 180ms ease;
}

.pref-toast.is-on {
  opacity: 1;
  transform: translateX(-50%) translateY(0);
}

.pref-layer button:focus-visible {
  outline: 2px solid var(--tk-color-primary);
  outline-offset: 2px;
}
</style>
