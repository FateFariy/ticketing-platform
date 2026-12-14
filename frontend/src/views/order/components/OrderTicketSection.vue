<script setup lang="ts">
import type { OrderResp } from '@/api/types/order'
import { formatPrice, formatSeatNo } from '@/utils/format'

interface Props {
  order: OrderResp
}

defineProps<Props>()
</script>

<template>
  <section class="order-tickets">
    <h2 class="order-tickets__title">座位明细</h2>
    <div class="order-tickets__line order-tickets__line--head">
      <span>座位号</span>
      <span>单价</span>
    </div>
    <div v-for="ticket in order.tickets" :key="ticket.seatId" class="order-tickets__line">
      <span>{{ formatSeatNo(ticket.rowNo, ticket.colNo) }}</span>
      <span>¥{{ formatPrice(ticket.price) }}</span>
    </div>
    <div class="order-tickets__footer">
      <span>共 {{ order.tickets.length }} 张</span>
      <strong>合计 ¥{{ formatPrice(order.orderPrice) }}</strong>
    </div>
  </section>
</template>

<style scoped lang="scss">
.order-tickets__title {
  margin: 0 0 var(--tk-space-4);
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.order-tickets__line {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: var(--tk-space-4);
  padding: var(--tk-space-3) 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-variant-numeric: tabular-nums;

  &--head {
    padding-top: 0;
    color: var(--tk-color-text-muted);
    font-size: var(--tk-font-xs);
  }

  &:not(.order-tickets__line--head) + &:not(.order-tickets__line--head) {
    border-top: 1px solid var(--tk-color-divider);
  }
}

.order-tickets__footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-top: var(--tk-space-4);
  border-top: 1px solid var(--tk-color-border);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);

  strong {
    color: var(--tk-color-primary);
    font-size: var(--tk-font-lg);
    font-variant-numeric: tabular-nums;
  }
}
</style>
