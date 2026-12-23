<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'

import OrderPagination from './components/OrderPagination.vue'
import OrderStatusTabs from './components/OrderStatusTabs.vue'
import OrderTable from './components/OrderTable.vue'
import { useMeOrders } from './composables/useMeOrders'

const router = useRouter()

const {
  status,
  page,
  pageSize,
  orders,
  total,
  failed,
  failedMessage,
  actionError,
  selectStatus,
  goToPage,
  retry,
  cancel,
  refund,
} = useMeOrders()

onMounted(() => {
  void retry()
})

/** 去支付进入支付发起跳板，查看进入订单详情 */
function goPay(orderNo: string): void {
  void router.push(`/pay/${orderNo}`)
}

function goDetail(orderNo: string): void {
  void router.push(`/orders/${orderNo}`)
}
</script>

<template>
  <section class="order-list">
    <div class="order-list__head">
      <h1 class="order-list__title">我的订单</h1>
      <div class="order-list__kicker">My Account</div>
    </div>

    <OrderStatusTabs :status="status" @change="selectStatus" />

    <div v-if="failed" class="order-list__state">
      <p class="order-list__state-text">{{ failedMessage }}</p>
      <button type="button" class="order-list__action" @click="retry">重试</button>
    </div>

    <template v-else>
      <p v-if="actionError" class="order-list__action-error">{{ actionError }}</p>
      <section class="order-list__card" aria-label="订单列表">
        <template v-if="orders.length > 0">
          <OrderTable
            :orders="orders"
            @pay="goPay"
            @open="goDetail"
            @cancel="cancel"
            @refund="refund"
          />
          <div class="order-list__hairline" aria-hidden="true"></div>
          <OrderPagination :total="total" :page="page" :page-size="pageSize" @change="goToPage" />
        </template>
        <div v-else class="order-list__empty">
          <b>该状态下暂无订单</b>
          <p>你还没有这个状态的订单，换个状态看看。</p>
        </div>
      </section>
    </template>
  </section>
</template>

<style scoped lang="scss">
.order-list {
  display: flex;
  flex-direction: column;
}

.order-list__head {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}

.order-list__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-2xl);
  font-weight: 900;
  letter-spacing: 1px;
  line-height: 1.25;
}

.order-list__kicker {
  display: flex;
  gap: 10px;
  align-items: center;
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  letter-spacing: 2.4px;
  text-transform: uppercase;

  &::before {
    width: 8px;
    height: 8px;
    content: '';
    background: var(--tk-color-primary);
    flex: none;
  }
}

.order-list__card {
  margin-top: 14px;
  overflow: hidden;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.order-list__hairline {
  height: 1px;
  background: var(--tk-color-border);
}

.order-list__state {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-4);
  align-items: center;
  padding: calc(var(--tk-space-8) * 2) 0;
}

.order-list__state-text {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-md);
}

.order-list__action {
  padding: var(--tk-space-2) var(--tk-space-5);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.order-list__action-error {
  margin: 14px 0 0;
  padding: var(--tk-space-3) var(--tk-space-4);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.order-list__empty {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: center;
  padding: 64px var(--tk-space-6) 68px;
  text-align: center;

  b {
    color: var(--tk-color-text);
    font-size: var(--tk-font-card-title);
    font-weight: 600;
    line-height: 22px;
  }

  p {
    margin: 0;
    color: var(--tk-color-text-muted);
    font-size: var(--tk-font-xs);
    line-height: 20px;
  }
}
</style>
