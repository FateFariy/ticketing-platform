<script lang="ts" setup>
import type {OrderResp} from '@/api/types/order'
import {formatPrice, formatSeatNo} from '@/utils/format'

interface Props {
  order: OrderResp
}

const props = defineProps<Props>()

const PLACEHOLDER = '—'
</script>

<template>
  <section class="order-tickets">
    <h2 class="order-tickets__title">座位明细</h2>
    <template v-if="props.order.tickets.length > 0">
      <div v-for="ticket in props.order.tickets" :key="ticket.seatId" class="order-tickets__grid">
        <div class="order-tickets__cell">
          <small>座位号</small>
          <b>{{ formatSeatNo(ticket.rowNo, ticket.colNo) }}</b>
        </div>
        <div class="order-tickets__cell">
          <small>票档</small>
          <b class="is-sub">{{ ticket.categoryName || PLACEHOLDER }}</b>
        </div>
        <div class="order-tickets__cell">
          <small>单价</small>
          <b class="is-num">¥{{ formatPrice(ticket.price) }}</b>
        </div>
      </div>
    </template>
    <div v-else class="order-tickets__grid">
      <div class="order-tickets__cell">
        <small>座位号</small>
        <b>{{ PLACEHOLDER }}</b>
      </div>
      <div class="order-tickets__cell">
        <small>票档</small>
        <b class="is-sub">{{ PLACEHOLDER }}</b>
      </div>
      <div class="order-tickets__cell">
        <small>单价</small>
        <b class="is-num">{{ PLACEHOLDER }}</b>
      </div>
    </div>

    <div class="order-tickets__total">
      <span class="order-tickets__count">共 {{ props.order.tickets.length }} 张</span>
      <span class="order-tickets__sum"
      ><em>合计</em>¥{{ formatPrice(props.order.orderPrice) }}</span
      >
    </div>
  </section>
</template>

<style lang="scss" scoped>
.order-tickets {
  margin-top: 18px;
  padding-top: 18px;
  border-top: 1px solid var(--tk-color-border);
}

.order-tickets__title {
  margin: 0 0 var(--tk-space-3);
  color: var(--tk-color-text);
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  letter-spacing: 0.5px;
}

.order-tickets__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  column-gap: var(--tk-space-6);

  & + & {
    margin-top: 10px;
  }
}

.order-tickets__cell {
  padding: var(--tk-space-2) 0;
  border-top: 1px solid var(--tk-color-divider);

  small {
    display: block;
    margin-bottom: var(--tk-space-1);
    color: var(--tk-color-text-muted);
    font-size: var(--tk-font-badge);
    letter-spacing: 0.5px;
  }

  b {
    color: var(--tk-color-text);
    font-size: var(--tk-font-sm);
    font-weight: 500;
    overflow-wrap: anywhere;
  }

  b.is-num {
    font-family: var(--tk-font-num);
    font-variant-numeric: tabular-nums;
    letter-spacing: 0.3px;
  }

  b.is-sub {
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-chip);
    font-weight: 400;
  }
}

.order-tickets__total {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-top: 14px;
  padding-top: var(--tk-space-4);
  border-top: 1px solid var(--tk-color-border);
}

.order-tickets__count {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
}

.order-tickets__sum {
  color: var(--tk-color-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-total);
  font-variant-numeric: tabular-nums;
  font-weight: 700;
  letter-spacing: 0.3px;
  white-space: nowrap;

  em {
    margin-right: var(--tk-space-2);
    color: var(--tk-color-text-muted);
    font-family: var(--tk-font-sans);
    font-size: var(--tk-font-xs);
    font-style: normal;
    font-weight: 400;
    letter-spacing: 0;
  }
}

@media (max-width: 768px) {
  .order-tickets__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
