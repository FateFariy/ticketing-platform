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

/** 空态入口回到首页 */
function goHome(): void {
  void router.push('/')
}

/** 去支付与查看直接导航至已注册的占位路径 */
function goCheckout(orderNo: string): void {
  void router.push(`/checkout/${orderNo}`)
}

function goDetail(orderNo: string): void {
  void router.push(`/orders/${orderNo}`)
}
</script>

<template>
  <section class="order-list">
    <h1 class="order-list__title">我的订单</h1>

    <OrderStatusTabs :status="status" @change="selectStatus" />

    <div v-if="failed" class="order-list__state">
      <p class="order-list__state-text">{{ failedMessage }}</p>
      <button type="button" class="order-list__action" @click="retry">重试</button>
    </div>

    <div v-else-if="orders.length === 0" class="order-list__state">
      <p class="order-list__state-text">暂无订单</p>
      <button type="button" class="order-list__action" @click="goHome">去看演出</button>
    </div>

    <template v-else>
      <p v-if="actionError" class="order-list__action-error">{{ actionError }}</p>
      <OrderTable
        :orders="orders"
        @pay="goCheckout"
        @view="goDetail"
        @cancel="cancel"
        @refund="refund"
      />
      <OrderPagination
        :total="total"
        :page="page"
        :page-size="pageSize"
        @change="goToPage"
      />
    </template>
  </section>
</template>

<style scoped lang="scss">
.order-list {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-5);
}

.order-list__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-xl);
  font-weight: 600;
}

.order-list__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-4);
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
  margin: 0;
  padding: var(--tk-space-3) var(--tk-space-4);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}
</style>
