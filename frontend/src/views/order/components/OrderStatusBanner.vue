<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import type { OrderResp } from '@/api/types/order'
import { formatCountdown } from '@/utils/format'

interface Props {
  order: OrderResp
  checking: boolean
}

const props = defineProps<Props>()
const emit = defineEmits<{
  pay: []
  cancel: []
  refund: []
}>()

const router = useRouter()
const now = ref(Date.now())
let timer: number | undefined

/** 状态徽章文案，未知状态不展示徽章 */
function statusLabel(status: number): string {
  switch (status) {
    case 0:
      return '待支付'
    case 1:
      return '已支付'
    case 2:
      return '已取消'
    case 3:
      return '已退款'
    default:
      return ''
  }
}

/** 状态徽章配色类名 */
function statusClass(status: number): string {
  switch (status) {
    case 0:
      return 'status-banner__status--pending'
    case 1:
      return 'status-banner__status--paid'
    case 2:
    case 3:
      return 'status-banner__status--closed'
    default:
      return ''
  }
}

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
  if (props.order.status !== 0) return
  refreshNow()
  if (remaining.value === '' || remaining.value === '00:00') return
  timer = window.setInterval(refreshNow, 1000)
}

const remaining = computed<string>(() => {
  if (props.checking || props.order.status !== 0) return ''
  return formatCountdown(props.order.payDeadline, now.value)
})

const canPay = computed<boolean>(() => {
  return remaining.value !== '' && remaining.value !== '00:00'
})

watch(
  () => [props.order.status, props.order.payDeadline],
  () => {
    startTimer()
  },
  { immediate: true },
)

onUnmounted(stopTimer)

function goBack(): void {
  void router.push('/orders')
}
</script>

<template>
  <section class="status-banner">
    <button
      type="button"
      class="status-banner__back"
      aria-label="返回订单列表"
      @click="goBack"
    >
      <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <path d="M19 12H5" />
        <path d="m12 19-7-7 7-7" />
      </svg>
    </button>
    <div class="status-banner__head">
      <span v-if="!checking && statusLabel(order.status)" class="status-banner__status" :class="statusClass(order.status)">
        {{ statusLabel(order.status) }}
      </span>
      <p v-if="!checking && remaining" class="status-banner__hint">
        请在 {{ remaining }} 内完成支付，超时订单将自动取消
      </p>
    </div>
    <div class="status-banner__actions">
      <template v-if="!checking && canPay">
        <button type="button" class="status-banner__action is-primary" @click="emit('pay')">去支付</button>
        <button type="button" class="status-banner__action" @click="emit('cancel')">取消订单</button>
      </template>
      <button
        v-else-if="!checking && order.status === 1"
        type="button"
        class="status-banner__action"
        @click="emit('refund')"
      >
        退款
      </button>
    </div>
  </section>
</template>

<style scoped lang="scss">
.status-banner {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: var(--tk-space-4);
  align-items: center;
  padding: var(--tk-space-4) var(--tk-space-5);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
}

.status-banner__back {
  display: flex;
  width: 28px;
  height: 28px;
  justify-content: center;
  align-items: center;
  padding: 0;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: 999px;
  cursor: pointer;

  &:hover {
    color: var(--tk-color-accent);
  }
}

.status-banner__head {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: var(--tk-space-2);
}

.status-banner__status {
  width: fit-content;
  padding: var(--tk-space-1) var(--tk-space-3);
  border-radius: var(--tk-radius-sm);

  &--pending {
    color: var(--tk-color-limit-text);
    background: var(--tk-color-selected-soft);
  }

  &--paid {
    color: var(--tk-color-success);
    background: var(--tk-color-limit-bg);
  }

  &--closed {
    color: var(--tk-color-text-muted);
    background: var(--tk-color-divider);
  }
}

.status-banner__hint {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
}

.status-banner__actions {
  display: flex;
  gap: var(--tk-space-2);
}

.status-banner__action {
  min-width: 88px;
  height: 40px;
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-pill-bg);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover {
    color: var(--tk-color-text);
  }

  &.is-primary {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);

    &:hover {
      background: var(--tk-color-accent);
    }
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}

@media (max-width: 768px) {
  .status-banner {
    grid-template-columns: auto minmax(0, 1fr);
  }

  .status-banner__actions {
    grid-column: 2;
    flex-wrap: wrap;
  }
}
</style>
