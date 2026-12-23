<script setup lang="ts">
import { computed } from 'vue'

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
  <nav v-if="props.total > 0" class="order-pagination" aria-label="订单分页">
    <span class="order-pagination__info">
      共 {{ props.total }} 条 · 第 {{ props.page }}/{{ totalPages }} 页
    </span>
    <div class="order-pagination__actions">
      <button
        type="button"
        class="order-pagination__button"
        :disabled="atFirstPage"
        @click="prevPage"
      >
        上一页
      </button>
      <button
        type="button"
        class="order-pagination__button"
        :disabled="atLastPage"
        @click="nextPage"
      >
        下一页
      </button>
    </div>
  </nav>
</template>

<style scoped lang="scss">
.order-pagination {
  display: flex;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: flex-end;
  padding: 14px var(--tk-space-6);
}

.order-pagination__info {
  margin-right: 6px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
}

.order-pagination__actions {
  display: flex;
  gap: var(--tk-space-2);
}

.order-pagination__button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 30px;
  padding: 0 13px;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    border-color 0.16s,
    color 0.16s;

  &:hover:not(:disabled) {
    color: var(--tk-color-text);
    border-color: var(--tk-color-ink);
  }

  &:disabled {
    color: var(--tk-color-text-muted);
    cursor: default;
    background: var(--tk-color-pill-bg);
    border-color: transparent;
  }

  &:focus-visible:not(:disabled) {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}
</style>
