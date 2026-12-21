<script setup lang="ts">
import { ref } from 'vue'

import type { OrderItem } from '@/api/types/order'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { formatPrice } from '@/utils/format'

interface Props {
  orders: OrderItem[]
}

const props = defineProps<Props>()

/** 订单列表容器，用于首屏错峰入场 */
const tableRef = ref<HTMLElement | null>(null)
useStaggerReveal(tableRef, () => props.orders.length)

const emit = defineEmits<{
  pay: [orderNo: string]
  cancel: [orderNo: string]
  refund: [orderNo: string]
  open: [orderNo: string]
}>()

/** 状态徽章文案，未知状态不展示徽章 */
function statusLabel(status: number): string {
  switch (status) {
    case 0:
      return '待支付'
    case 1:
      return '已支付'
    case 2:
      return '已取消'
    case 3:
      return '已退款'
    default:
      return ''
  }
}

/** 状态徽章配色类名 */
function statusClass(status: number): string {
  switch (status) {
    case 0:
      return 'order-table__badge--pending'
    case 1:
      return 'order-table__badge--paid'
    case 2:
    case 3:
      return 'order-table__badge--closed'
    default:
      return ''
  }
}
</script>

<template>
  <div ref="tableRef" class="order-table">
    <article
      v-for="item in props.orders"
      :key="item.orderNo"
      class="order-table__row"
      @click="emit('open', item.orderNo)"
    >
      <div class="order-table__poster">
        <ImageWithFallback
          :src="item.imageUrl"
          :alt="item.title"
          fallback-icon-size="18px"
        />
      </div>

      <div class="order-table__info">
        <p class="order-table__title">{{ item.title }}</p>
        <p class="order-table__order-no">{{ item.orderNo }}</p>
        <p class="order-table__created-at">{{ item.createdAt }}</p>
      </div>

      <div class="order-table__meta">
        <span class="order-table__price">¥{{ formatPrice(item.orderPrice) }}</span>
        <span v-if="statusLabel(item.status)" class="order-table__badge" :class="statusClass(item.status)">
          {{ statusLabel(item.status) }}
        </span>
      </div>

      <div class="order-table__actions">
        <template v-if="item.status === 0">
          <button
            type="button"
            class="order-table__action is-primary"
            @click.stop="emit('pay', item.orderNo)"
          >
            去支付
          </button>
          <button type="button" class="order-table__action" @click.stop="emit('cancel', item.orderNo)">
            取消
          </button>
        </template>
        <button
          v-else-if="item.status === 1"
          type="button"
          class="order-table__action"
          @click.stop="emit('refund', item.orderNo)"
        >
          退款
        </button>
      </div>
    </article>
  </div>
</template>

<style scoped lang="scss">
.order-table {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
}

.order-table__row {
  display: grid;
  grid-template-columns: 72px minmax(0, 1fr) auto auto;
  gap: var(--tk-space-5);
  align-items: center;
  padding: var(--tk-space-4);
  cursor: pointer;

  &:not(:last-child) {
    border-bottom: 1px solid var(--tk-color-divider);
  }
}

.order-table__poster {
  width: 72px;
  height: 96px;
  overflow: hidden;
}

.order-table__info {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: var(--tk-space-2);
}

.order-table__title {
  overflow: hidden;
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.order-table__order-no {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.order-table__created-at {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.order-table__meta {
  display: flex;
  flex-direction: row;
  gap: var(--tk-space-2);
  align-items: center;
}

.order-table__price {
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.order-table__badge {
  padding: var(--tk-space-1) var(--tk-space-3);
  font-size: var(--tk-font-badge);
  font-weight: 500;
  border-radius: var(--tk-radius-banner);

  &--pending {
    color: var(--tk-color-limit-text);
    background: var(--tk-color-selected-soft);
  }

  &--paid {
    color: var(--tk-color-success);
    background: var(--tk-color-limit-bg);
  }

  &--closed {
    color: var(--tk-color-text-muted);
    background: var(--tk-color-divider);
  }
}

.order-table__actions {
  display: flex;
  gap: var(--tk-space-2);
  justify-content: flex-end;
  // 固定为两枚按钮的宽度，保证仅有一枚或没有按钮时右端仍与主操作列对齐
  min-width: calc(64px * 2 + var(--tk-space-2));
}

.order-table__action {
  min-width: 64px;
  height: 30px;
  padding: 0 var(--tk-space-3);
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-pill-bg);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover {
    color: var(--tk-color-text);
  }

  &.is-primary {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);

    &:hover {
      background: var(--tk-color-accent);
    }
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}

@media (max-width: 768px) {
  .order-table__row {
    grid-template-columns: 56px minmax(0, 1fr);
    gap: var(--tk-space-3);
  }

  .order-table__poster {
    width: 56px;
    height: 76px;
  }

  .order-table__meta,
  .order-table__actions {
    grid-column: 2;
    align-items: flex-start;
    flex-direction: row;
    flex-wrap: wrap;
  }
}
</style>
