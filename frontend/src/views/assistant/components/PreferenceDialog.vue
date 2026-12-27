<script lang="ts" setup>
import {computed, nextTick, onMounted, onUnmounted, ref, watch} from 'vue'

import type {PreferenceView} from '../types.ts'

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
const allSelected = computed(
  () => props.preferences.length > 0 && selectedIds.value.length === props.preferences.length,
)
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

// 列表刷新后清理已不存在的选中项，避免批量计数与列表不符
watch(
  () => props.preferences,
  (list) => {
    if (!selectedIds.value.length) return
    const valid = new Set(list.map((item) => item.id))
    const next = selectedIds.value.filter((id) => valid.has(id))
    if (next.length === selectedIds.value.length) return
    selectedIds.value = next
    batchArmed.value = false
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
  <div
    v-if="modelValue"
    aria-labelledby="pref-title"
    aria-modal="true"
    class="pref-layer"
    role="dialog"
  >
    <div class="pref-scrim" @click="close"></div>
    <div class="pref-dialog">
      <div class="pref-head">
        <div>
          <div id="pref-title" class="pref-title">偏好管理</div>
          <div class="pref-subtitle">只保存类型、场馆与艺人的长期喜好，可随时查看与删除</div>
        </div>
        <button
          ref="closeButton"
          aria-label="关闭偏好管理"
          class="pref-icon-btn"
          type="button"
          @click="close"
        >
          <svg
            aria-hidden="true"
            fill="none"
            height="16"
            stroke="currentColor"
            stroke-linecap="round"
            stroke-width="1.8"
            viewBox="0 0 24 24"
            width="16"
          >
            <path d="M6 6l12 12M18 6L6 18"/>
          </svg>
        </button>
      </div>

      <div class="pref-body">
        <div class="pref-section-head">
          <span class="pref-section-title">长期偏好</span>
          <span class="pref-section-meta">{{ preferences.length }} 项</span>
          <label v-if="preferences.length" class="pref-select-all">
            <input :checked="allSelected" type="checkbox" @change="toggleAll"/>
            全选
          </label>
        </div>

        <div class="pref-list">
          <p v-if="failed" class="pref-empty">偏好加载失败，请稍后重试</p>
          <p v-else-if="loading && !preferences.length" class="pref-empty">加载中...</p>
          <p v-else-if="!preferences.length" class="pref-empty">
            还没有长期偏好，聊过几次后我会在这里显示。
          </p>
          <template v-else>
            <div
              v-for="item in preferences"
              :key="item.id"
              :class="{
                'is-confirming': confirmingId === item.id,
                'is-selected': selectedIds.includes(item.id),
              }"
              class="pref-row"
            >
              <input
                :aria-label="`选择偏好：${item.value}`"
                :checked="selectedIds.includes(item.id)"
                class="pref-check"
                type="checkbox"
                @change="toggleSelect(item.id)"
              />
              <span
                :class="item.polarity === 'avoid' ? 'pref-badge--avoid' : 'pref-badge--prefer'"
                class="pref-badge"
              >
                {{ item.polarity === 'avoid' ? '不喜欢' : '喜欢' }}
              </span>
              <div class="pref-row__text">
                <div class="pref-row__value">
                  <span class="pref-dim">{{ item.dimension }}</span>{{ item.value }}
                </div>
                <div :title="item.quote" class="pref-row__quote">你说过：「{{ item.quote }}」</div>
              </div>
              <div class="pref-row__right">
                <span class="pref-row__when">{{ item.time }}</span>
                <button
                  :aria-label="`删除偏好：${item.value}`"
                  class="pref-del"
                  type="button"
                  @click="askRemove(item.id)"
                >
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
                    <path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5"/>
                  </svg>
                </button>
              </div>
              <div class="pref-row__confirm">
                <span>删除这条偏好？</span>
                <button class="is-confirm" type="button" @click="confirmRemove(item.id)">
                  删除
                </button>
                <button type="button" @click="cancelRemove">取消</button>
              </div>
            </div>
          </template>
        </div>

        <div v-if="selectedIds.length" class="pref-batch-bar">
          <span class="pref-batch-count">已选 {{ selectedIds.length }} 项</span>
          <button class="pref-batch-del" type="button" @click="handleBatchRemove">
            {{ batchArmed ? '再点一次确认删除' : '删除所选' }}
          </button>
        </div>
        <button class="pref-clear" type="button" @click="handleClear">
          {{ clearArmed ? '再点一次确认清空全部' : '清空全部偏好' }}
        </button>
        <p class="pref-hint">
          删除后立即生效，下一轮推荐不再使用该偏好；城市、时间与预算只在当前对话生效，不会写入长期偏好。
        </p>
      </div>

      <div class="pref-foot">
        <span>偏好仅用于推荐排序，不涉及订单或支付</span>
      </div>
    </div>
    <div :class="{ 'is-on': notice }" aria-live="polite" class="pref-toast" role="status">
      {{ notice }}
    </div>
  </div>
</template>

<style lang="scss" scoped>
.pref-layer {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: flex;
  align-items: center;
  justify-content: center;
}

.pref-scrim {
  position: absolute;
  inset: 0;
  background: var(--tk-color-scrim);
}

.pref-dialog {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  width: min(680px, calc(100vw - 48px));
  height: min(650px, calc(100vh - 96px));
  overflow: hidden;
  background: var(--tk-assistant-canvas);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-dialog);
}

.pref-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 24px 28px 18px;
  border-bottom: 1px solid var(--tk-assistant-hairline);
}

.pref-title {
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-xl);
  font-weight: 900;
  line-height: 32px;
  color: var(--tk-assistant-ink);
  letter-spacing: 1px;
}

.pref-subtitle {
  margin-top: var(--tk-space-1);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  color: var(--tk-assistant-muted);
}

.pref-icon-btn {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  color: var(--tk-assistant-muted);
  cursor: pointer;
  background: transparent;
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-sm);
  transition: color var(--tk-assistant-motion-fast),
  background var(--tk-assistant-motion-fast),
  border-color var(--tk-assistant-motion-fast);

  &:hover {
    color: var(--tk-assistant-ink);
    background: var(--tk-assistant-raised);
    border-color: var(--tk-assistant-hairline-strong);
  }
}

.pref-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  padding: var(--tk-space-4) 28px 20px;
  overflow: hidden;
}

.pref-section-head {
  display: flex;
  gap: var(--tk-space-2);
  align-items: baseline;
}

.pref-section-title {
  font-size: var(--tk-font-chip);
  font-weight: 600;
  color: var(--tk-assistant-ink);
  letter-spacing: 0.2px;
}

.pref-section-meta {
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-muted);
}

.pref-select-all {
  display: inline-flex;
  gap: var(--tk-space-1);
  align-items: center;
  margin-left: auto;
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-ink-2);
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

.pref-select-all input:focus-visible,
.pref-check:focus-visible {
  outline: 2px solid var(--tk-color-primary);
  outline-offset: 2px;
}

.pref-list {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-2);
  min-height: 0;
  padding-right: var(--tk-space-1);
  margin-top: 12px;
  overflow-y: auto;
  scrollbar-color: var(--tk-color-scrollbar) transparent;
  scrollbar-width: thin;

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

.pref-empty {
  padding: 36px 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-assistant-muted);
  text-align: center;
}

.pref-row {
  position: relative;
  display: flex;
  flex: none;
  gap: var(--tk-space-3);
  align-items: center;
  min-height: 66px;
  padding: 10px var(--tk-space-3);
  background: var(--tk-assistant-raised);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-sm);
  transition: border-color var(--tk-assistant-motion-fast),
  background var(--tk-assistant-motion-fast);

  &:hover {
    border-color: var(--tk-assistant-hairline-strong);
  }
}

.pref-row.is-selected {
  background: var(--tk-color-selected-soft);
  border-color: var(--tk-color-primary-light);
}

.pref-row__confirm {
  position: absolute;
  inset: 0;
  display: none;
  gap: var(--tk-space-2);
  align-items: center;
  justify-content: flex-end;
  padding: 0 var(--tk-space-3);
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-ink-2);
  background: var(--tk-assistant-raised);
  border-radius: var(--tk-radius-sm);
}

.pref-row.is-confirming .pref-row__confirm {
  display: flex;
}

.pref-row__confirm button {
  padding: 5px 12px;
  font: inherit;
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-ink-2);
  cursor: pointer;
  background: var(--tk-assistant-raised);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-sm);
  transition: border-color var(--tk-assistant-motion-fast),
  color var(--tk-assistant-motion-fast),
  background var(--tk-assistant-motion-fast);

  &:hover {
    color: var(--tk-assistant-ink);
    border-color: var(--tk-assistant-hairline-strong);
  }
}

.pref-row__confirm button.is-confirm {
  color: var(--tk-color-paper);
  background: var(--tk-assistant-ink);
  border-color: var(--tk-assistant-ink);

  &:hover {
    color: var(--tk-color-paper);
    background: var(--tk-assistant-ink-2);
    border-color: var(--tk-assistant-ink-2);
  }
}

.pref-badge {
  flex: none;
  height: 20px;
  padding: 0 7px;
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 20px;
  white-space: nowrap;
  border-radius: var(--tk-radius-tag);
}

.pref-badge--prefer {
  color: var(--tk-color-ink);
  background: var(--tk-color-acid);
}

.pref-badge--avoid {
  color: var(--tk-color-danger);
  background: var(--tk-color-danger-soft);
}

.pref-row__text {
  flex: 1;
  min-width: 0;
}

.pref-row__value {
  font-size: var(--tk-font-chip);
  font-weight: 600;
  line-height: 20px;
  color: var(--tk-assistant-ink);
}

.pref-dim {
  margin-right: 6px;
  font-size: var(--tk-font-badge);
  font-weight: 400;
  color: var(--tk-assistant-muted);
}

.pref-row__quote {
  max-width: 420px;
  margin-top: 2px;
  overflow: hidden;
  font-size: var(--tk-font-badge);
  line-height: 17px;
  color: var(--tk-assistant-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pref-row__right {
  display: flex;
  flex: none;
  gap: var(--tk-space-1);
  align-items: center;
  margin-left: auto;
}

.pref-row__when {
  font-size: var(--tk-font-badge);
  font-variant-numeric: var(--tk-money-font-variant);
  color: var(--tk-assistant-muted);
}

.pref-del {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  color: var(--tk-assistant-muted);
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: var(--tk-radius-sm);
  transition: color var(--tk-assistant-motion-fast),
  background var(--tk-assistant-motion-fast);

  &:hover {
    color: var(--tk-color-danger);
    background: var(--tk-color-danger-soft);
  }
}

.pref-batch-bar {
  display: flex;
  gap: var(--tk-space-3);
  align-items: center;
  margin-top: 12px;
}

.pref-batch-count {
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-ink-2);
}

.pref-batch-del {
  padding: 5px 12px;
  font: inherit;
  font-size: var(--tk-font-badge);
  color: var(--tk-color-on-primary);
  cursor: pointer;
  background: var(--tk-color-danger);
  border: 1px solid var(--tk-color-danger);
  border-radius: var(--tk-radius-sm);
  transition: background var(--tk-assistant-motion-fast);

  &:hover {
    background: var(--tk-color-danger-dark);
  }
}

.pref-clear {
  align-self: flex-start;
  padding: 2px 0;
  margin-top: 12px;
  font: inherit;
  font-size: var(--tk-font-badge);
  font-weight: 500;
  color: var(--tk-color-danger);
  cursor: pointer;
  background: none;
  border: 0;

  &:hover {
    text-decoration: underline;
  }
}

.pref-hint {
  margin: 10px 0 0;
  font-size: var(--tk-font-badge);
  line-height: 18px;
  color: var(--tk-assistant-muted);
}

.pref-foot {
  padding: 12px 28px;
  background: var(--tk-assistant-surface);
  border-top: 1px solid var(--tk-assistant-hairline);

  span {
    font-size: var(--tk-font-badge);
    color: var(--tk-assistant-muted);
  }
}

.pref-toast {
  position: fixed;
  bottom: 64px;
  left: 50%;
  z-index: 80;
  padding: 10px var(--tk-space-4);
  font-size: var(--tk-font-xs);
  color: var(--tk-color-paper);
  pointer-events: none;
  background: var(--tk-assistant-ink);
  border-radius: var(--tk-radius-sm);
  opacity: 0;
  transform: translateX(-50%) translateY(6px);
  transition: opacity var(--tk-assistant-motion-fast) ease,
  transform var(--tk-assistant-motion-fast) ease;
}

.pref-toast.is-on {
  opacity: 1;
  transform: translateX(-50%) translateY(0);
}

@media (prefers-reduced-motion: no-preference) {
  .pref-scrim {
    animation: prefScrimIn 160ms ease-out both;
  }

  .pref-dialog {
    animation: prefDialogIn var(--tk-assistant-motion-base) var(--tk-assistant-ease-out) both;
  }
}

@media (prefers-reduced-motion: reduce) {
  .pref-toast,
  .pref-icon-btn,
  .pref-row,
  .pref-row__confirm button,
  .pref-batch-del,
  .pref-del {
    transition: none;
  }
}

@keyframes prefScrimIn {
  from {
    opacity: 0;
  }
}

@keyframes prefDialogIn {
  from {
    opacity: 0;
    translate: 0 8px;
  }
}

.pref-layer button:focus-visible {
  outline: 2px solid var(--tk-color-primary);
  outline-offset: 2px;
}

@media (max-width: 600px) {
  .pref-head {
    padding: 18px 16px 14px;
  }

  .pref-body {
    padding: 14px 16px 16px;
  }

  .pref-foot {
    padding: 10px 16px;
  }

  .pref-row__quote {
    max-width: 44vw;
  }
}
</style>
