<script lang="ts" setup>
import {computed} from 'vue'

import type {OrderResp} from '@/api/types/order'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import {formatPrice} from '@/utils/format'

interface Props {
  order: OrderResp
}

const props = defineProps<Props>()

/** 单张票价取首张座位，缺失时回退到订单总价 */
const unitPrice = computed<string>(() => {
  const first = props.order.tickets[0]
  return formatPrice(first?.price ?? props.order.orderPrice)
})

const location = computed<string>(() => {
  const text = [props.order.venue, props.order.city].filter(Boolean).join(' · ')
  return text || '—'
})
</script>

<template>
  <RouterLink :to="`/programs/${order.programId}`" class="order-program">
    <div class="order-program__poster">
      <ImageWithFallback :alt="order.title" :src="order.imageUrl" fallback-icon-size="18px"/>
    </div>
    <div class="order-program__info">
      <h2 class="order-program__title">{{ order.title }}</h2>
      <p class="order-program__location">{{ location }}</p>
    </div>
    <p class="order-program__unit">¥{{ unitPrice }}<small>/ 张</small></p>
  </RouterLink>
</template>

<style lang="scss" scoped>
.order-program {
  display: grid;
  grid-template-columns: 72px minmax(0, 1fr) auto;
  gap: 22px;
  align-items: center;
  padding-bottom: 18px;
  border-bottom: 1px solid var(--tk-color-divider);
  cursor: pointer;
  text-decoration: none;

  &:hover .order-program__title {
    color: var(--tk-color-primary);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 4px;
  }
}

.order-program__poster {
  width: 72px;
  height: 96px;
  overflow: hidden;
  background: var(--tk-color-ink);
  border-radius: var(--tk-radius-tag);
}

.order-program__info {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 6px;
}

.order-program__title {
  overflow: hidden;
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-show-title);
  font-weight: 900;
  letter-spacing: 0.5px;
  line-height: 28px;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 0.16s;
}

.order-program__location {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
}

.order-program__unit {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-unit);
  font-variant-numeric: tabular-nums;
  font-weight: 700;
  text-align: right;
  white-space: nowrap;

  small {
    margin-left: 2px;
    color: var(--tk-color-text-muted);
    font-family: var(--tk-font-sans);
    font-size: var(--tk-font-xs);
    font-weight: 400;
  }
}

@media (max-width: 768px) {
  .order-program {
    grid-template-columns: 56px minmax(0, 1fr);
    gap: var(--tk-space-4);
  }

  .order-program__poster {
    width: 56px;
    height: 76px;
  }

  .order-program__unit {
    grid-column: 2;
    text-align: left;
  }
}
</style>
