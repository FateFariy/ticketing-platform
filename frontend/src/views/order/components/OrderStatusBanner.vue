<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'

import type { OrderResp } from '@/api/types/order'
import { formatCountdown } from '@/utils/format'

interface Props {
  order: OrderResp
  confirming: boolean
  timedOut: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{
  pay: []
  cancel: []
  refund: []
}>()

const STATUS_LABELS: Record<number, string> = {
  0: '待支付',
  1: '已支付',
  2: '已取消',
  3: '已退款',
}

const STATUS_CLASSES: Record<number, string> = {
  0: 'is-warn',
  1: 'is-ok',
  2: 'is-muted',
  3: 'is-danger',
}

const STATUS_DESCRIPTIONS: Record<number, string> = {
  0: '',
  1: '支付已完成，电子票已发放至我的订单',
  2: '订单已取消，座位已释放，订单不可恢复',
  3: '退款已原路退回，到账时间以支付渠道为准',
}

const CONFIRMING_DESC = '正在按订单号查询支付结果…'
const TIMED_OUT_DESC = '支付结果尚未确认，请稍后查看订单状态'

const now = ref(Date.now())
let timer: number | undefined

/** 状态卡配色：确认中优先于订单实际状态 */
const cardClass = computed<string>(() => {
  if (props.confirming) return 'is-confirming'
  return STATUS_CLASSES[props.order.status] ?? 'is-muted'
})

/** 状态卡标题 */
const statusTitle = computed<string>(() => {
  if (props.confirming) return '支付结果确认中'
  return STATUS_LABELS[props.order.status] ?? ''
})

/** 状态卡说明，待支付状态单独渲染倒计时数字 */
const statusDesc = computed<string>(() => {
  if (props.confirming) return CONFIRMING_DESC
  if (props.timedOut) return TIMED_OUT_DESC
  return STATUS_DESCRIPTIONS[props.order.status] ?? ''
})

/** 仅待支付状态展示倒计时说明 */
const isCountdownDesc = computed<boolean>(
  () => !props.confirming && !props.timedOut && props.order.status === 0,
)

/** 操作区仅在确认中或轮询超时态隐藏，其余按订单状态展示 */
const showActions = computed<boolean>(() => !props.confirming && !props.timedOut)

function stopTimer(): void {
  if (timer !== undefined) {
    window.clearInterval(timer)
    timer = undefined
  }
}

function refreshNow(): void {
  now.value = Date.now()
  if (formatCountdown(props.order.payDeadline, now.value) === '00:00') {
    stopTimer()
  }
}

function startTimer(): void {
  stopTimer()
  if (props.confirming || props.timedOut || props.order.status !== 0) return
  refreshNow()
  if (remaining.value === '' || remaining.value === '00:00') return
  timer = window.setInterval(refreshNow, 1000)
}

const remaining = computed<string>(() => {
  if (props.confirming || props.timedOut || props.order.status !== 0) return ''
  return formatCountdown(props.order.payDeadline, now.value)
})

const canPay = computed<boolean>(() => {
  return remaining.value !== '' && remaining.value !== '00:00'
})

watch(
  () => [props.order.status, props.order.payDeadline, props.confirming, props.timedOut],
  () => {
    startTimer()
  },
  { immediate: true },
)

onUnmounted(stopTimer)
</script>

<template>
  <section class="status-card" :class="cardClass" aria-label="订单状态">
    <div class="status-card__body">
      <div class="status-card__title" aria-live="polite">{{ statusTitle }}</div>
      <p v-if="isCountdownDesc" class="status-card__desc">
        请在 <b class="status-card__countdown">{{ remaining }}</b> 内完成支付，超时订单将自动取消
      </p>
      <p v-else-if="statusDesc" class="status-card__desc">{{ statusDesc }}</p>
    </div>

    <div v-if="showActions" class="status-card__actions">
      <template v-if="props.order.status === 0">
        <button v-if="canPay" type="button" class="status-card__pay" @click="emit('pay')">
          去支付
        </button>
        <button v-if="canPay" type="button" class="status-card__ghost" @click="emit('cancel')">
          取消订单
        </button>
      </template>
      <button
        v-else-if="props.order.status === 1"
        type="button"
        class="status-card__ghost"
        @click="emit('refund')"
      >
        申请退款
      </button>
    </div>
  </section>
</template>

<style scoped lang="scss">
.status-card {
  display: flex;
  gap: var(--tk-space-5);
  align-items: center;
  min-height: 96px;
  padding: 22px var(--tk-space-6);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  transition:
    background 0.24s,
    border-color 0.24s;

  &.is-warn {
    background: var(--tk-color-warn-bg);
    border-color: var(--tk-color-warn-border);

    .status-card__title {
      color: var(--tk-color-warn-text);
    }
  }

  &.is-ok {
    background: var(--tk-color-ok-bg);
    border-color: var(--tk-color-ok-border);

    .status-card__title {
      color: var(--tk-color-success);
    }
  }

  &.is-muted {
    background: var(--tk-color-canceled-bg);
    border-color: var(--tk-color-border);

    .status-card__title {
      color: var(--tk-color-text-secondary);
    }
  }

  &.is-danger {
    background: var(--tk-color-danger-soft);
    border-color: var(--tk-color-danger-border);

    .status-card__title {
      color: var(--tk-color-danger);
    }
  }

  &.is-confirming {
    background: var(--tk-color-confirming-bg);
    border-color: var(--tk-color-confirming-border);

    .status-card__title {
      color: var(--tk-color-primary-dark);
    }
  }
}

.status-card__body {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-2);
  min-width: 0;
}

.status-card__title {
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-status);
  font-weight: 900;
  letter-spacing: 1px;
  line-height: 1.25;
  white-space: nowrap;
}

.status-card__desc {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
  line-height: 20px;
}

.status-card__countdown {
  color: var(--tk-color-warn-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-action);
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}

.status-card__actions {
  display: flex;
  flex: none;
  gap: 10px;
  align-items: center;
  margin-left: auto;
}

.status-card__pay,
.status-card__ghost {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 42px;
  padding: 0;
  font-family: inherit;
  font-size: var(--tk-font-sm);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    background 0.16s,
    border-color 0.16s,
    color 0.16s;
}

.status-card__pay {
  width: 132px;
  color: var(--tk-color-on-primary);
  font-weight: 600;
  background: var(--tk-color-primary);
  border: 0;

  &:hover {
    background: var(--tk-color-primary-dark);
  }
}

.status-card__ghost {
  width: 120px;
  color: var(--tk-color-text-secondary);
  font-weight: 500;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);

  &:hover {
    color: var(--tk-color-text);
    border-color: var(--tk-color-ink);
  }
}

.status-card__pay:focus-visible,
.status-card__ghost:focus-visible {
  outline: 1px solid var(--tk-color-primary);
  outline-offset: 2px;
}

@media (max-width: 768px) {
  .status-card {
    flex-wrap: wrap;
    gap: var(--tk-space-4);
    padding: var(--tk-space-4) var(--tk-space-5);
  }

  .status-card__actions {
    width: 100%;
    margin-left: 0;
  }
}
</style>
