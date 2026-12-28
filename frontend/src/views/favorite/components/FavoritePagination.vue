<script lang="ts" setup>
import {computed} from 'vue'

interface Props {
  total: number
  page: number
  pageSize: number
}

const props = defineProps<Props>()

const emit = defineEmits<{ change: [page: number] }>()

/** 总页数，至少为 1 页 */
const totalPages = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))
const atFirstPage = computed(() => props.page <= 1)
const atLastPage = computed(() => props.page >= totalPages.value)

function prevPage(): void {
  if (!atFirstPage.value) {
    emit('change', props.page - 1)
  }
}

function nextPage(): void {
  if (!atLastPage.value) {
    emit('change', props.page + 1)
  }
}
</script>

<template>
  <nav v-if="props.total > 0" aria-label="收藏分页" class="favorite-pagination">
    <span class="favorite-pagination__info">
      共 {{ props.total }} 条 · 第 {{ props.page }}/{{ totalPages }} 页
    </span>
    <div class="favorite-pagination__actions">
      <button
        :disabled="atFirstPage"
        class="favorite-pagination__button"
        type="button"
        @click="prevPage"
      >
        上一页
      </button>
      <button
        :disabled="atLastPage"
        class="favorite-pagination__button"
        type="button"
        @click="nextPage"
      >
        下一页
      </button>
    </div>
  </nav>
</template>

<style lang="scss" scoped>
.favorite-pagination {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--tk-space-5);
  margin-top: var(--tk-space-6);
}

.favorite-pagination__info {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.favorite-pagination__actions {
  display: flex;
  gap: var(--tk-space-2);
}

.favorite-pagination__button {
  min-width: 64px;
  height: 32px;
  padding: 0 var(--tk-space-3);
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-pill-bg);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover:not(:disabled) {
    color: var(--tk-color-text);
  }

  &:disabled {
    color: var(--tk-color-text-muted);
    cursor: not-allowed;
  }

  &:focus-visible:not(:disabled) {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}
</style>
