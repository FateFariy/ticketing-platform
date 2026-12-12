<script setup lang="ts">
import { ref } from 'vue'

/** QuickSearchPayload：快捷检索提交给父级的筛选条件 */
export interface QuickSearchPayload {
  keyword: string
  genres?: string
}

const emit = defineEmits<{ (e: 'search', payload: QuickSearchPayload): void }>()

const GENRES = ['全部', '演唱会', '话剧', '音乐剧'] as const
type Genre = (typeof GENRES)[number]

const keyword = ref('')
const selectedGenre = ref<Genre>('全部')

function selectGenre(genre: Genre): void {
  selectedGenre.value = genre
}

// 表单提交统一承接按钮点击与输入框回车，保证两种触发方式生成相同的 payload
function submitSearch(): void {
  const payload: QuickSearchPayload = {
    keyword: keyword.value.trim(),
  }
  if (selectedGenre.value !== '全部') {
    payload.genres = selectedGenre.value
  }
  emit('search', payload)
}
</script>

<template>
  <form class="quick-search" role="search" @submit.prevent="submitSearch">
    <div class="quick-search__field">
      <svg class="quick-search__icon" viewBox="0 0 16 16" aria-hidden="true">
        <circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" stroke-width="1.5" />
        <path d="M11 11l4 4" fill="none" stroke="currentColor" stroke-width="1.5" />
      </svg>
      <input
        v-model="keyword"
        class="quick-search__input"
        type="search"
        name="keyword"
        placeholder="搜索演出、艺人或场馆"
        aria-label="搜索关键词"
      />
    </div>

    <span class="quick-search__divider" aria-hidden="true"></span>

    <div class="quick-search__genres" role="group" aria-label="演出类型">
      <button
        v-for="genre in GENRES"
        :key="genre"
        class="quick-search__genre"
        :class="{ 'is-selected': genre === selectedGenre }"
        type="button"
        :aria-pressed="genre === selectedGenre"
        @click="selectGenre(genre)"
      >
        {{ genre }}
      </button>
    </div>

    <button class="quick-search__submit" type="submit">搜索</button>
  </form>
</template>

<style scoped lang="scss">
.quick-search {
  display: flex;
  align-items: center;
  gap: var(--tk-space-5);
  height: 64px;
  padding: 0 var(--tk-space-3) 0 var(--tk-space-7);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: 32px;
  box-shadow: var(--tk-shadow-search);
}

.quick-search__field {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  gap: var(--tk-space-4);
  min-width: 0;
}

.quick-search__icon {
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  color: var(--tk-color-text-muted);
}

.quick-search__input {
  flex: 1 1 auto;
  min-width: 0;
  font-family: inherit;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text);
  background: none;
  border: none;
  outline: none;

  &::placeholder {
    color: var(--tk-color-text-muted);
  }
}

.quick-search__divider {
  flex: 0 0 auto;
  width: 1px;
  height: 30px;
  background: var(--tk-color-border);
}

.quick-search__genres {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 10px;
}

.quick-search__genre {
  height: 34px;
  padding: 0 var(--tk-space-4);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-pill-bg);
  border: none;
  border-radius: 17px;
  cursor: pointer;

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
  }
}

.quick-search__submit {
  flex: 0 0 auto;
  width: 90px;
  height: 46px;
  margin-left: auto;
  font-family: inherit;
  font-size: var(--tk-font-action);
  font-weight: 600;
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);
  border: none;
  border-radius: 23px;
  cursor: pointer;

  &:hover {
    background: var(--tk-color-accent);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
  }
}

@media (max-width: 768px) {
  .quick-search {
    flex-wrap: wrap;
    height: auto;
    gap: var(--tk-space-3);
    padding: var(--tk-space-4);
    border-radius: var(--tk-radius-lg);
  }

  .quick-search__field {
    flex: 1 1 100%;
  }

  .quick-search__divider {
    display: none;
  }

  .quick-search__submit {
    margin-left: 0;
  }
}
</style>
