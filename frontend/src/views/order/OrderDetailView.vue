<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import OrderInfoSection from './components/OrderInfoSection.vue'
import OrderProgramCard from './components/OrderProgramCard.vue'
import OrderStatusBanner from './components/OrderStatusBanner.vue'
import OrderTicketSection from './components/OrderTicketSection.vue'
import { useOrderDetail } from './composables/useOrderDetail'

const route = useRoute()
const router = useRouter()

const orderNo = computed<string>(() => {
  const value = route.params.orderNo
  if (typeof value === 'string') return value
  return Array.isArray(value) ? (value[0] ?? '') : ''
})

const { order, notFound, failed, failedMessage, actionError, payConfirming, payCheckTimedOut, startPayReturnCheck, retry, cancel, refund } =
  useOrderDetail(orderNo)

const fromPay = computed(() => route.query.from === 'pay')

onMounted(() => {
  if (fromPay.value) void startPayReturnCheck()
  else void retry()
})

function goBack(): void {
  void router.push('/orders')
}

function goPay(): void {
  void router.push(`/pay/${orderNo.value}`)
}
</script>

<template>
  <section class="order-detail">
    <h1 class="order-detail__title">订单详情</h1>

    <div v-if="notFound" class="order-detail__state">
      <p class="order-detail__state-text">订单不存在或无法查看</p>
      <button type="button" class="order-detail__action" @click="goBack">返回订单列表</button>
    </div>

    <div v-else-if="failed" class="order-detail__state">
      <p class="order-detail__state-text">{{ failedMessage }}</p>
      <button type="button" class="order-detail__action" @click="retry">重试</button>
    </div>

    <template v-else-if="order">
      <p v-if="actionError" class="order-detail__action-error">{{ actionError }}</p>
      <p v-if="payConfirming" class="order-detail__pay-check">支付结果确认中…</p>
      <p v-else-if="payCheckTimedOut" class="order-detail__pay-check">支付结果尚未确认，请稍后查看订单状态</p>
      <OrderStatusBanner
        :order="order"
        :checking="payConfirming || payCheckTimedOut"
        @pay="goPay"
        @cancel="cancel"
        @refund="refund"
      />
      <div class="order-detail__panel">
        <OrderProgramCard :order="order" />
        <div class="order-detail__divider"></div>
        <OrderInfoSection :order="order" />
        <div class="order-detail__divider"></div>
        <OrderTicketSection :order="order" />
      </div>
    </template>
  </section>
</template>

<style scoped lang="scss">
.order-detail {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-5);
}

.order-detail__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-xl);
  font-weight: 600;
}

.order-detail__panel {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
  padding: var(--tk-space-6);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
}

.order-detail__divider {
  height: 1px;
  background: var(--tk-color-divider);
}

.order-detail__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-4);
  padding: calc(var(--tk-space-8) * 2) 0;
}

.order-detail__state-text {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-md);
}

.order-detail__action {
  padding: var(--tk-space-2) var(--tk-space-5);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.order-detail__action-error {
  margin: 0;
  padding: var(--tk-space-3) var(--tk-space-4);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.order-detail__pay-check {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
}
</style>
