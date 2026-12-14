<script setup lang="ts">
import { computed } from 'vue'

import type { OrderResp } from '@/api/types/order'
import { formatPrice } from '@/utils/format'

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
  return [props.order.venue, props.order.city].filter(Boolean).join(' · ')
})
</script>

<template>
  <section class="order-program-card">
    <div class="order-program-card__poster">
      <img v-if="order.imageUrl" :src="order.imageUrl" :alt="order.title" />
      <div v-else class="order-program-card__placeholder" aria-hidden="true"></div>
    </div>
    <div class="order-program-card__info">
      <h2 class="order-program-card__title">{{ order.title }}</h2>
      <p class="order-program-card__location">{{ location }}</p>
    </div>
    <p class="order-program-card__price">¥{{ unitPrice }} / 张</p>
  </section>
</template>

<style scoped lang="scss">
.order-program-card {
  display: grid;
  grid-template-columns: 72px minmax(0, 1fr) auto;
  gap: var(--tk-space-5);
  align-items: center;
}

.order-program-card__poster {
  width: 72px;
  height: 96px;
  overflow: hidden;
  border-radius: var(--tk-radius-sm);

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
}

.order-program-card__placeholder {
  width: 100%;
  height: 100%;
  background: var(--tk-gradient-brand);
}

.order-program-card__info {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: var(--tk-space-2);
}

.order-program-card__title {
  overflow: hidden;
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.order-program-card__location {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
}

.order-program-card__price {
  margin: 0;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-md);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  text-align: right;
}

@media (max-width: 768px) {
  .order-program-card {
    grid-template-columns: 56px minmax(0, 1fr);
  }

  .order-program-card__poster {
    width: 56px;
    height: 76px;
  }

  .order-program-card__price {
    grid-column: 2;
    text-align: left;
  }
}
</style>
