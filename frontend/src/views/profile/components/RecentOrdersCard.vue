<script lang="ts" setup>
import {ref} from 'vue'
import {RouterLink} from 'vue-router'

import type {OrderItem} from '@/api/types/order'
import {useStaggerReveal} from '@/composables/useStaggerReveal'
import {formatPrice} from '@/utils/format'

import {orderStatusLabel} from '../utils/profileFormat'

interface Props {
  orders: OrderItem[]
  failed: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  retry: []
}>()

/** 最近订单列表容器，用于首屏错峰入场 */
const listRef = ref<HTMLElement | null>(null)
useStaggerReveal(listRef, () => props.orders.length)

/** 状态配色：待支付警示、已支付成功，其余（已取消/已退款）弱化 */
function statusClass(status: number): string {
  if (status === 0) return 'is-warn'
  if (status === 1) return 'is-ok'
  return 'is-muted'
}
</script>

<template>
  <section aria-labelledby="recent-orders-title" class="recent-orders">
    <div class="recent-orders__head">
      <h2 id="recent-orders-title" class="recent-orders__title">最近订单</h2>
      <RouterLink class="recent-orders__link" to="/orders">查看全部订单 →</RouterLink>
    </div>

    <div v-if="failed" class="recent-orders__state">
      <span>加载失败，请稍后重试</span>
      <button class="recent-orders__retry" type="button" @click="emit('retry')">重试</button>
    </div>

    <p v-else-if="orders.length === 0" class="recent-orders__state">暂无订单</p>

    <div v-else ref="listRef" class="recent-orders__list">
      <RouterLink
        v-for="item in orders"
        :key="item.orderNo"
        :to="`/orders/${item.orderNo}`"
        class="recent-orders__row"
      >
        <span class="recent-orders__name">{{ item.title }}</span>
        <span class="recent-orders__amount">¥{{ formatPrice(item.orderPrice) }}</span>
        <span :class="statusClass(item.status)" class="recent-orders__status">
          {{ orderStatusLabel(item.status) }}
        </span>
      </RouterLink>
    </div>
  </section>
</template>

<style lang="scss" scoped>
.recent-orders {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow: hidden;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.recent-orders__head {
  display: flex;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: space-between;
  padding: 18px var(--tk-space-6) 0;
}

.recent-orders__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
  line-height: 24px;
  letter-spacing: 0.3px;
}

.recent-orders__link {
  padding-bottom: 1px;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-xs);
  font-weight: 500;
  line-height: 18px;
  text-decoration: none;
  white-space: nowrap;
  border-bottom: 1px solid transparent;

  &:hover {
    border-color: var(--tk-color-primary);
  }
}

.recent-orders__state {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: center;
  margin: 0;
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
  min-height: 0;
  margin-top: 10px;
}

.recent-orders__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 110px 72px;
  gap: var(--tk-space-3);
  align-items: center;
  min-height: 44px;
  padding: 0 var(--tk-space-6);
  color: inherit;
  font-size: var(--tk-font-chip);
  line-height: 20px;
  text-decoration: none;
  border-top: 1px solid var(--tk-color-divider);
  transition: background 0.16s;

  &:first-child {
    border-top: 0;
  }

  &:hover {
    background: var(--tk-color-row-hover);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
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
  font-family: var(--tk-font-num);
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.recent-orders__status {
  font-size: var(--tk-font-xs);
  font-weight: 500;
  text-align: right;

  &.is-warn {
    color: var(--tk-color-warn-text);
  }

  &.is-ok {
    color: var(--tk-color-success);
  }

  &.is-muted {
    color: var(--tk-color-text-muted);
  }
}

@media (max-width: 520px) {
  .recent-orders__row {
    grid-template-columns: minmax(0, 1fr) auto auto;
  }
}
</style>
