<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import OrderInfoSection from './components/OrderInfoSection.vue'
import OrderProgramCard from './components/OrderProgramCard.vue'
import OrderStatusBanner from './components/OrderStatusBanner.vue'
import OrderTicketSection from './components/OrderTicketSection.vue'
import { useOrderDetail } from './composables/useOrderDetail'

type ConfirmKind = 'cancel' | 'refund'

interface ConfirmConfig {
  title: string
  desc: string
  cancelText: string
  okText: string
}

const CONFIRM_CONFIGS: Record<ConfirmKind, ConfirmConfig> = {
  cancel: {
    title: '取消订单',
    desc: '取消后已锁定的座位会被释放，订单不可恢复。',
    cancelText: '保留订单',
    okText: '确认取消',
  },
  refund: {
    title: '申请退款',
    desc: '退款申请提交后，款项将原路退回，座位不再恢复。',
    cancelText: '再想想',
    okText: '确认退款',
  },
}

const route = useRoute()
const router = useRouter()

const orderNo = computed<string>(() => {
  const value = route.params.orderNo
  if (typeof value === 'string') return value
  return Array.isArray(value) ? (value[0] ?? '') : ''
})

const {
  order,
  notFound,
  failed,
  failedMessage,
  actionError,
  payConfirming,
  payCheckTimedOut,
  startPayReturnCheck,
  retry,
  cancel,
  refund,
} = useOrderDetail(orderNo)

const fromPay = computed(() => route.query.from === 'pay')

const confirmVisible = ref(false)
const confirmKind = ref<ConfirmKind>('cancel')
const confirmSubmitting = ref(false)

const confirmConfig = computed<ConfirmConfig>(() => CONFIRM_CONFIGS[confirmKind.value])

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

/** 打开取消/退款二次确认弹窗，提交中不重复打开 */
function openConfirm(kind: ConfirmKind): void {
  if (confirmSubmitting.value) return
  confirmKind.value = kind
  confirmVisible.value = true
}

/** 确认后先关闭弹窗再调用接口，失败提示在页面内联展示 */
async function confirmAction(): Promise<void> {
  const kind = confirmKind.value
  confirmVisible.value = false
  confirmSubmitting.value = true
  try {
    if (kind === 'cancel') await cancel()
    else await refund()
  } finally {
    confirmSubmitting.value = false
  }
}
</script>

<template>
  <section class="order-detail">
    <div class="order-detail__head">
      <button type="button" class="order-detail__back" aria-label="返回订单列表" @click="goBack">
        <svg
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M19 12H5" />
          <path d="m12 19-7-7 7-7" />
        </svg>
      </button>
      <div class="order-detail__heading">
        <h1 class="order-detail__title">订单详情</h1>
        <div class="order-detail__kicker">Order Detail</div>
      </div>
    </div>

    <section v-if="notFound" class="order-detail__missing">
      <b>订单不存在或无权查看</b>
      <p>请确认订单号是否正确，或返回订单列表重新选择。</p>
      <button type="button" class="order-detail__missing-btn" @click="goBack">返回我的订单</button>
    </section>

    <div v-else-if="failed" class="order-detail__state">
      <p class="order-detail__state-text">{{ failedMessage }}</p>
      <button type="button" class="order-detail__action" @click="retry">重试</button>
    </div>

    <template v-else-if="order">
      <p v-if="actionError" class="order-detail__action-error">{{ actionError }}</p>
      <OrderStatusBanner
        class="order-detail__status"
        :order="order"
        :confirming="payConfirming"
        :timed-out="payCheckTimedOut"
        @pay="goPay"
        @cancel="openConfirm('cancel')"
        @refund="openConfirm('refund')"
      />
      <section class="order-detail__panel" aria-label="订单与座位明细">
        <OrderProgramCard :order="order" />
        <OrderInfoSection :order="order" />
        <OrderTicketSection :order="order" />
      </section>
    </template>

    <el-dialog
      v-model="confirmVisible"
      class="order-confirm-dialog"
      width="440px"
      align-center
      :show-close="false"
      :close-on-click-modal="!confirmSubmitting"
      :close-on-press-escape="!confirmSubmitting"
    >
      <template #header>
        <h2 class="order-confirm-dialog__title">{{ confirmConfig.title }}</h2>
      </template>
      <p class="order-confirm-dialog__desc">{{ confirmConfig.desc }}</p>
      <template #footer>
        <div class="order-confirm-dialog__foot">
          <el-button
            class="order-confirm-dialog__ghost"
            :disabled="confirmSubmitting"
            @click="confirmVisible = false"
          >
            {{ confirmConfig.cancelText }}
          </el-button>
          <el-button
            class="order-confirm-dialog__danger"
            type="danger"
            :loading="confirmSubmitting"
            @click="confirmAction"
          >
            {{ confirmConfig.okText }}
          </el-button>
        </div>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped lang="scss">
.order-detail {
  display: flex;
  flex-direction: column;
}

.order-detail__head {
  display: flex;
  gap: var(--tk-space-4);
  align-items: center;
}

.order-detail__back {
  display: grid;
  flex: none;
  width: 34px;
  height: 34px;
  padding: 0;
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: 50%;
  place-items: center;
  cursor: pointer;
  transition:
    background 0.16s,
    border-color 0.16s,
    color 0.16s;

  svg {
    width: 14px;
    height: 14px;
  }

  &:hover {
    color: var(--tk-color-paper);
    background: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

.order-detail__heading {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

.order-detail__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-detail-title);
  font-weight: 900;
  letter-spacing: 1px;
  line-height: 1.25;
}

.order-detail__kicker {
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

.order-detail__status {
  margin-top: 22px;
}

.order-detail__panel {
  margin-top: 18px;
  padding: var(--tk-space-6) var(--tk-space-6) var(--tk-space-5);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.order-detail__missing {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-2);
  align-items: center;
  margin-top: 18px;
  padding: 56px var(--tk-space-6) 60px;
  text-align: center;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);

  b {
    color: var(--tk-color-text);
    font-family: var(--tk-font-serif);
    font-size: var(--tk-font-dialog-title);
    font-weight: 900;
    letter-spacing: 0.8px;
  }

  p {
    margin: 0;
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-chip);
    line-height: 20px;
  }
}

.order-detail__missing-btn {
  height: 32px;
  margin-top: 10px;
  padding: 0 14px;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: transparent;
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    background 0.16s,
    border-color 0.16s,
    color 0.16s;

  &:hover {
    color: var(--tk-color-text);
    background: var(--tk-color-surface);
    border-color: var(--tk-color-ink);
  }
}

.order-detail__state {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-4);
  align-items: center;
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
  margin: 18px 0 0;
  padding: var(--tk-space-3) var(--tk-space-4);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.order-detail__action-error + .order-detail__status {
  margin-top: var(--tk-space-3);
}

.order-confirm-dialog__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-dialog-title);
  font-weight: 900;
  letter-spacing: 0.8px;
}

.order-confirm-dialog__desc {
  margin: 10px 0 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
  line-height: 21px;
}

.order-confirm-dialog__foot {
  display: flex;
  gap: 10px;
  justify-content: flex-end;
  margin-top: 22px;
}

.order-confirm-dialog__ghost {
  height: 38px;
  padding: 0 18px;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
  background: transparent;
  border-color: var(--tk-color-border);
  border-radius: var(--tk-radius-sm);

  &:hover:not(:disabled) {
    color: var(--tk-color-text);
    background: var(--tk-color-surface);
    border-color: var(--tk-color-ink);
  }
}

.order-confirm-dialog__danger {
  height: 38px;
  padding: 0 18px;
  font-size: var(--tk-font-chip);
  background: var(--tk-color-danger);
  border-color: var(--tk-color-danger);
  border-radius: var(--tk-radius-sm);

  &:hover:not(:disabled) {
    background: var(--tk-color-danger-dark);
    border-color: var(--tk-color-danger-dark);
  }
}

:global(.order-confirm-dialog) {
  padding: 26px 28px 24px;
  background: var(--tk-color-surface);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-modal);
}

:global(.order-confirm-dialog .el-dialog__header) {
  margin: 0;
  padding: 0;
}

:global(.order-confirm-dialog .el-dialog__body) {
  padding: 0;
}

:global(.order-confirm-dialog .el-dialog__footer) {
  padding: 0;
}
</style>
