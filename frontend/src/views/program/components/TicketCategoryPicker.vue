<script setup lang="ts">
import type { ProgramCategoryItem } from '@/api/types/program'
import { formatPrice } from '@/utils/format'

interface Props {
  items: ProgramCategoryItem[]
  selectedId: string
  remainCategoryId: string
  realtimeRemain: number
  loading: boolean
  failed: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  select: [ticketCategoryId: string]
  retry: []
}>()

// 仅当前查询的票档使用实时余量，其余沿用详情接口快照
function effectiveRemain(item: ProgramCategoryItem): number {
  return props.remainCategoryId === item.ticketCategoryId ? props.realtimeRemain : item.remain
}
</script>

<template>
  <!-- 空数组时由父级渲染空态，本组件不占位 -->
  <div v-if="props.items.length > 0" class="ticket-category-picker">
    <div class="ticket-category-picker__list">
      <el-badge
        v-for="item in props.items"
        :key="item.ticketCategoryId"
        class="ticket-category-picker__badge"
        value="售罄"
        type="info"
        :hidden="effectiveRemain(item) > 0"
        :offset="[-6, 4]"
      >
        <button
          type="button"
          class="ticket-category-picker__item"
          :class="{
            'is-selected': item.ticketCategoryId === props.selectedId,
            'is-sold-out': effectiveRemain(item) <= 0,
          }"
          :disabled="effectiveRemain(item) <= 0"
          :aria-pressed="item.ticketCategoryId === props.selectedId ? 'true' : 'false'"
          @click="emit('select', item.ticketCategoryId)"
        >
          <span class="ticket-category-picker__name">
            {{ item.ticketCategoryId === props.selectedId ? `✓ ${item.name}` : item.name }}
          </span>
          <span class="ticket-category-picker__price">¥{{ formatPrice(item.price) }}</span>
        </button>
      </el-badge>
    </div>

    <div class="ticket-category-picker__status">
      <span v-if="props.loading" class="ticket-category-picker__loading">余票查询中…</span>
      <div v-if="props.failed" class="ticket-category-picker__error">
        <span>余票信息加载失败</span>
        <button type="button" class="ticket-category-picker__retry" @click="emit('retry')">
          重试
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.ticket-category-picker__list {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-3);
}

.ticket-category-picker__item {
  display: flex;
  min-width: 191px;
  height: 52px;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-2);
  padding: var(--tk-space-3) var(--tk-space-4);
  color: var(--tk-color-text);
  font: inherit;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
  cursor: pointer;

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }

  &.is-selected {
    color: var(--tk-color-accent);
    background: var(--tk-color-selected-soft);
    border-color: var(--tk-color-primary);
  }

  // 售罄样式置于选中之后，确保置灰优先
  &.is-sold-out {
    color: var(--tk-color-text-muted);
    background: var(--tk-color-bg);
    cursor: not-allowed;
  }
}

.ticket-category-picker__name {
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.ticket-category-picker__price {
  color: var(--tk-color-primary);
  font-size: var(--tk-font-price);
  font-weight: 600;
}

.ticket-category-picker__badge {
  display: inline-flex;

  :deep(.el-badge__content) {
    font-size: var(--tk-font-badge);
  }
}

.ticket-category-picker__status {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-1);
  margin-top: var(--tk-space-2);
}

.ticket-category-picker__loading {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.ticket-category-picker__error {
  display: flex;
  align-items: center;
  gap: var(--tk-space-2);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
}

.ticket-category-picker__retry {
  padding: var(--tk-space-1) var(--tk-space-2);
  color: var(--tk-color-primary);
  font: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-primary);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}
</style>
