<script setup lang="ts">
import { ref } from 'vue'

/** 快捷检索提交给父级的检索条件 */
interface QuickSearchPayload {
  keyword: string
}

const emit = defineEmits<{ (e: 'search', payload: QuickSearchPayload): void }>()

const keyword = ref('')
const inputRef = ref<HTMLInputElement | null>(null)

/** 清空关键词并交还焦点，避免用户重新点击输入框 */
function clearKeyword(): void {
  keyword.value = ''
  inputRef.value?.focus()
}

// 表单提交统一承接按钮点击与输入框回车，保证两种触发方式生成相同的 payload
function submitSearch(): void {
  emit('search', { keyword: keyword.value.trim() })
}
</script>

<template>
  <form class="quick-search" role="search" @submit.prevent="submitSearch">
    <svg class="quick-search__icon" viewBox="0 0 20 20" aria-hidden="true">
      <circle cx="8.5" cy="8.5" r="5.6" />
      <path d="m13 13 4 4" stroke-linecap="round" />
    </svg>
    <input
      ref="inputRef"
      v-model="keyword"
      class="quick-search__input"
      type="text"
      name="keyword"
      placeholder="搜索演出、艺人或场馆"
      aria-label="搜索关键词"
    />
    <button
      v-if="keyword"
      class="quick-search__clear"
      type="button"
      aria-label="清空关键词"
      @click="clearKeyword"
    >
      ✕
    </button>
    <button class="quick-search__submit" type="submit">搜索 →</button>
  </form>
</template>

<style scoped lang="scss">
.quick-search {
  display: flex;
  align-items: center;
  gap: 14px;
  height: 50px;
  margin-top: var(--tk-space-6);
  border-bottom: 1px solid var(--tk-color-ink);
}

.quick-search__icon {
  flex: none;
  width: 18px;
  height: 18px;
  fill: none;
  stroke: var(--tk-color-text-secondary);
  stroke-width: 1.7;
}

.quick-search__input {
  flex: 1;
  min-width: 0;
  padding: 0;
  color: var(--tk-color-text);
  font-family: inherit;
  font-size: 15px;
  background: none;
  border: 0;
  outline: none;

  &::placeholder {
    color: var(--tk-color-text-muted);
  }
}

.quick-search__clear {
  display: grid;
  flex: none;
  place-items: center;
  width: 22px;
  height: 22px;
  padding: 0;
  color: var(--tk-color-text-secondary);
  font-size: 11px;
  line-height: 1;
  background: var(--tk-color-pill-bg);
  border: 0;
  border-radius: 50%;
  cursor: pointer;
  transition:
    background 0.16s,
    color 0.16s;

  &:hover {
    color: var(--tk-color-paper);
    background: var(--tk-color-ink);
  }
}

.quick-search__submit {
  flex: none;
  height: 36px;
  padding: 0 var(--tk-space-5);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  font-weight: 600;
  white-space: nowrap;
  background: var(--tk-color-primary);
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 0.16s;

  &:hover {
    background: var(--tk-color-primary-dark);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

@media (max-width: 768px) {
  .quick-search {
    height: 44px;
    margin-top: var(--tk-space-3);
  }

  .quick-search__input {
    font-size: var(--tk-font-sm);
  }
}
</style>
