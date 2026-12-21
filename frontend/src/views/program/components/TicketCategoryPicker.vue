<script setup lang="ts">
import { ref } from 'vue'

import type { ProgramCategoryItem } from '@/api/types/program'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { formatPrice } from '@/utils/format'

interface Props {
  items: ProgramCategoryItem[]
  selectedId: string
  remainCategoryId: string
  realtimeRemain: number
  failed: boolean
  /** 是否已开售；未开售时不按快照余量判定售罄 */
  onSale: boolean
}

const props = defineProps<Props>()

/** 票档列表容器，用于首屏错峰入场 */
const listRef = ref<HTMLElement | null>(null)
useStaggerReveal(listRef, () => props.items.length)

const emit = defineEmits<{
  select: [ticketCategoryId: string]
  retry: []
}>()

// 仅当前查询的票档使用实时余量，其余沿用详情接口快照
function effectiveRemain(item: ProgramCategoryItem): number {
  return props.remainCategoryId === item.ticketCategoryId ? props.realtimeRemain : item.remain
}

// 未开售时余量尚未开放，不按快照判定售罄，票档正常展示
function isSoldOut(item: ProgramCategoryItem): boolean {
  return props.onSale && effectiveRemain(item) <= 0
}
</script>

<template>
  <!-- 空数组时由父级渲染空态，本组件不占位 -->
  <div v-if="props.items.length > 0" class="ticket-category-picker">
    <div ref="listRef" class="ticket-category-picker__list">
      <el-badge
        v-for="item in props.items"
        :key="item.ticketCategoryId"
        class="ticket-category-picker__badge"
        value="售罄"
        type="info"
        :hidden="!isSoldOut(item)"
        :offset="[0, 0]"
      >
        <button
          type="button"
          class="ticket-category-picker__item"
          :class="{
            'is-selected': item.ticketCategoryId === props.selectedId,
            'is-sold-out': isSoldOut(item),
          }"
          :disabled="isSoldOut(item)"
          :aria-pressed="item.ticketCategoryId === props.selectedId ? 'true' : 'false'"
          @click="emit('select', item.ticketCategoryId)"
        >
          <span class="ticket-category-picker__name">{{ item.name }}</span>
          <span class="ticket-category-picker__price">¥{{ formatPrice(item.price) }}</span>
        </button>
      </el-badge>
    </div>

    <div class="ticket-category-picker__status">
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
  width: 191px;
  height: 52px;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-2);
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-text);
  font: inherit;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-field-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }

  &.is-selected {
    border-color: var(--tk-color-primary);
    background: var(--tk-color-selected-soft);

    .ticket-category-picker__name,
    .ticket-category-picker__price {
      color: var(--tk-color-accent);
    }
  }

  // 售罄样式置于选中之后，确保置灰优先
  &.is-sold-out {
    padding-right: var(--tk-space-10); // 为右上角「售罄」徽章留位
    color: var(--tk-color-text-muted);
    background: var(--tk-color-disabled-bg);
    border-color: var(--tk-color-field-border);
    cursor: not-allowed;

    .ticket-category-picker__name,
    .ticket-category-picker__price {
      color: var(--tk-color-text-muted);
    }
  }
}

.ticket-category-picker__name {
  overflow: hidden;
  font-size: var(--tk-font-action);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ticket-category-picker__price {
  flex: none;
  font-size: var(--tk-font-price-lg);
  font-weight: 600;
  text-align: right;
}

.ticket-category-picker__badge {
  display: inline-flex;

  // el-badge 默认挂在容器外侧，改写为贴齐票档块内部右上角
  :deep(.el-badge__content) {
    top: 0;
    right: 0;
    transform: none;
    border-radius: 0 var(--tk-radius-sm) 0 var(--tk-radius-sm);
    font-size: var(--tk-font-badge);
  }
}

.ticket-category-picker__status {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-1);
  margin-top: var(--tk-space-2);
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
