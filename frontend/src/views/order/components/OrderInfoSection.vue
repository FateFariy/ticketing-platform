<script setup lang="ts">
import type { OrderResp } from '@/api/types/order'
import { formatShowTime } from '@/utils/format'

interface Props {
  order: OrderResp
}

defineProps<Props>()
</script>

<template>
  <section class="order-info">
    <h2 class="order-info__title">订单信息</h2>
    <dl class="order-info__grid">
      <div class="order-info__item">
        <dt class="order-info__label">订单号</dt>
        <dd class="order-info__value">{{ order.orderNo }}</dd>
      </div>
      <div class="order-info__item">
        <dt class="order-info__label">场次</dt>
        <dd class="order-info__value">{{ formatShowTime(order.showTime) }}</dd>
      </div>
      <div class="order-info__item">
        <dt class="order-info__label">创建时间</dt>
        <dd class="order-info__value">{{ order.createdAt }}</dd>
      </div>
    </dl>
  </section>
</template>

<style scoped lang="scss">
.order-info__title {
  margin: 0 0 var(--tk-space-4);
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.order-info__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--tk-space-4);
  margin: 0;
}

.order-info__item {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: var(--tk-space-2);
}

.order-info__label {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-weight: 500;
}

.order-info__value {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}

@media (max-width: 768px) {
  .order-info__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
