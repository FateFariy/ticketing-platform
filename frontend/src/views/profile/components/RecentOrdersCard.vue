<script setup lang="ts">
import { ref } from 'vue'

import type { OrderItem } from '@/api/types/order'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { formatPrice } from '@/utils/format'

import { orderStatusLabel } from '../utils/profileFormat'

interface Props {
  orders: OrderItem[]
  failed: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  retry: []
  viewAll: []
}>()

/** 最近订单列表容器，用于首屏错峰入场 */
const listRef = ref<HTMLElement | null>(null)
useStaggerReveal(listRef, () => props.orders.length)
</script>

<template>
  <section class="recent-orders" aria-labelledby="recent-orders-title">
    <div class="recent-orders__head">
      <h2 id="recent-orders-title" class="recent-orders__title">最近订单</h2>
      <button type="button" class="recent-orders__link" @click="emit('viewAll')">
        查看全部订单 →
      </button>
    </div>

    <div v-if="failed" class="recent-orders__state">
      <span>加载失败，请稍后重试</span>
      <button type="button" class="recent-orders__retry" @click="emit('retry')">重试</button>
    </div>

    <p v-else-if="orders.length === 0" class="recent-orders__state">暂无订单</p>

    <div v-else ref="listRef" class="recent-orders__list">
      <div v-for="item in orders" :key="item.orderNo" class="recent-orders__row">
        <span class="recent-orders__name">{{ item.title }}</span>
        <span class="recent-orders__amount">¥{{ formatPrice(item.orderPrice) }}</span>
        <span
          v-if="orderStatusLabel(item.status)"
          class="recent-orders__status"
          :class="{ 'is-paid': item.status === 1 }"
        >
          {{ orderStatusLabel(item.status) }}
        </span>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.recent-orders {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--tk-color-panel);
  border-radius: var(--tk-radius-md);
}

.recent-orders__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-3);
  padding: var(--tk-space-5) var(--tk-space-6) 0;
}

.recent-orders__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.recent-orders__link {
  padding: 0;
  color: var(--tk-color-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: none;
  border: none;
  cursor: pointer;

  &:hover {
    opacity: 0.72;
  }
}

.recent-orders__state {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: center;
  padding: var(--tk-space-8) var(--tk-space-6);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

.recent-orders__retry {
  padding: var(--tk-space-2) var(--tk-space-4);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.recent-orders__list {
  display: flex;
  flex: 1;
  flex-direction: column;
  margin-top: var(--tk-space-3);
}

.recent-orders__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 88px 64px;
  gap: var(--tk-space-3);
  align-items: center;
  padding: var(--tk-space-3) var(--tk-space-6);
  border-top: 1px solid var(--tk-color-divider);
  font-size: var(--tk-font-sm);

  &:first-child {
    border-top: 0;
  }
}

.recent-orders__name {
  overflow: hidden;
  color: var(--tk-color-text);
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.recent-orders__amount {
  color: var(--tk-color-text);
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.recent-orders__status {
  color: var(--tk-color-limit-text);
  font-size: var(--tk-font-xs);
  font-weight: 500;
  text-align: right;

  &.is-paid {
    color: var(--tk-color-success);
  }
}
</style>
