<script lang="ts" setup>
import {ref} from 'vue'

import type {OrderItem} from '@/api/types/order'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import {useStaggerReveal} from '@/composables/useStaggerReveal'
import {formatPrice} from '@/utils/format'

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

const PLACEHOLDER = '—'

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
      return 'order-table__badge--canceled'
    case 3:
      return 'order-table__badge--refunded'
    default:
      return ''
  }
}

/** 金额标签按订单状态区分口径 */
function amountLabel(status: number): string {
  switch (status) {
    case 0:
      return '应付'
    case 1:
      return '实付'
    default:
      return '订单金额'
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
        <ImageWithFallback :alt="item.title" :src="item.imageUrl" fallback-icon-size="18px"/>
      </div>

      <div class="order-table__info">
        <h3 class="order-table__title">{{ item.title }}</h3>
        <p class="order-table__where">
          {{ item.city || PLACEHOLDER }} · {{ item.venue || PLACEHOLDER }}
        </p>
        <div class="order-table__foot">
          <div class="order-table__chips">
            <span class="order-table__chip">{{ item.categoryName || PLACEHOLDER }}</span>
            <span class="order-table__chip">{{ item.ticketCount }} 张</span>
          </div>
          <span class="order-table__meta">下单 {{ item.createdAt }}</span>
        </div>
      </div>

      <div class="order-table__amount">
        <small class="order-table__amount-label">{{ amountLabel(item.status) }}</small>
        <span class="order-table__price">¥{{ formatPrice(item.orderPrice) }}</span>
      </div>

      <div class="order-table__status">
        <span
          v-if="statusLabel(item.status)"
          :class="statusClass(item.status)"
          class="order-table__badge"
        >
          {{ statusLabel(item.status) }}
        </span>
      </div>

      <div class="order-table__actions">
        <template v-if="item.status === 0">
          <button
            class="order-table__action is-primary"
            type="button"
            @click.stop="emit('pay', item.orderNo)"
          >
            去支付
          </button>
          <button
            class="order-table__action is-ghost"
            type="button"
            @click.stop="emit('cancel', item.orderNo)"
          >
            取消
          </button>
        </template>
        <button
          v-else-if="item.status === 1"
          class="order-table__action is-ghost"
          type="button"
          @click.stop="emit('refund', item.orderNo)"
        >
          退款
        </button>
      </div>
    </article>
  </div>
</template>

<style lang="scss" scoped>
.order-table {
  display: flex;
  flex-direction: column;
}

.order-table__row {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr) 124px 84px 148px;
  gap: var(--tk-space-4);
  align-items: center;
  padding: 14px var(--tk-space-6);
  border-bottom: 1px solid var(--tk-color-divider);
  cursor: pointer;
  transition: background 0.16s;

  &:hover {
    background: var(--tk-color-row-hover);

    .order-table__title {
      color: var(--tk-color-primary);
    }
  }

  &:last-child {
    border-bottom: 0;
  }
}

.order-table__poster {
  width: 64px;
  height: 86px;
  overflow: hidden;
  background: var(--tk-color-ink);
  border-radius: var(--tk-radius-tag);
}

.order-table__info {
  min-width: 0;
}

.order-table__title {
  overflow: hidden;
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  line-height: 22px;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 0.16s;
}

.order-table__where {
  overflow: hidden;
  margin: 3px 0 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.order-table__foot {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 12px;
  align-items: center;
  margin-top: var(--tk-space-2);
}

.order-table__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.order-table__chip {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 var(--tk-space-2);
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-badge);
  line-height: 1;
  white-space: nowrap;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-divider);
  border-radius: var(--tk-radius-tag);
}

.order-table__meta {
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  font-variant-numeric: tabular-nums;
  letter-spacing: 0.3px;
  line-height: 17px;
  white-space: nowrap;
}

.order-table__amount {
  display: flex;
  gap: 6px;
  align-items: baseline;
  justify-content: flex-end;
  white-space: nowrap;
}

.order-table__amount-label {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-badge);
  letter-spacing: 0.3px;
  line-height: 15px;
}

.order-table__price {
  color: var(--tk-color-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-md);
  font-variant-numeric: tabular-nums;
  font-weight: 700;
  text-align: right;
  white-space: nowrap;
}

.order-table__status {
  display: flex;
  justify-content: center;
}

.order-table__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 26px;
  padding: 0 10px;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  white-space: nowrap;
  border-radius: var(--tk-radius-tag);

  &--pending {
    color: var(--tk-color-warn-text);
    background: var(--tk-color-warn-bg);
  }

  &--paid {
    color: var(--tk-color-success);
    background: var(--tk-color-ok-bg);
  }

  &--canceled {
    color: var(--tk-color-canceled-text);
    background: var(--tk-color-canceled-bg);
  }

  &--refunded {
    color: var(--tk-color-danger);
    background: var(--tk-color-danger-soft);
  }
}

.order-table__actions {
  display: flex;
  gap: var(--tk-space-2);
  justify-content: flex-end;
}

.order-table__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 30px;
  padding: 0 13px;
  font-family: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  white-space: nowrap;
  border: 1px solid transparent;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 0.16s,
  border-color 0.16s,
  color 0.16s;

  &.is-primary {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);

    &:hover {
      background: var(--tk-color-primary-dark);
    }
  }

  &.is-ghost {
    color: var(--tk-color-text-secondary);
    background: transparent;
    border-color: var(--tk-color-border);

    &:hover {
      color: var(--tk-color-text);
      border-color: var(--tk-color-ink);
    }
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

@media (max-width: 768px) {
  .order-table__row {
    grid-template-columns: 56px minmax(0, 1fr);
    gap: var(--tk-space-3);
    padding: var(--tk-space-4);
  }

  .order-table__poster {
    width: 56px;
    height: 76px;
  }

  .order-table__amount,
  .order-table__status,
  .order-table__actions {
    grid-column: 2;
  }

  .order-table__amount,
  .order-table__status,
  .order-table__actions {
    justify-content: flex-start;
  }
}
</style>
