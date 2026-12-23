<script setup lang="ts">
import { computed } from 'vue'

import type { OrderResp } from '@/api/types/order'
import { formatShowTime } from '@/utils/format'

interface Props {
  order: OrderResp
}

const props = defineProps<Props>()

/** 支付渠道编码到展示文案的映射 */
const PAY_CHANNEL_LABELS: Record<string, string> = {
  alipay: '支付宝',
  wechat: '微信支付',
  unionpay: '银联云闪付',
}

const PLACEHOLDER = '—'

const showTime = computed<string>(() => formatShowTime(props.order.showTime) || PLACEHOLDER)

/** 支付方式仅在已持久化渠道时展示，映射为中文名称 */
const payChannelLabel = computed<string>(() => {
  const channel = props.order.payChannel
  if (!channel) return ''
  return PAY_CHANNEL_LABELS[channel] ?? channel
})
</script>

<template>
  <section class="order-info">
    <h2 class="order-info__title">订单信息</h2>
    <div class="order-info__grid">
      <div class="order-info__cell">
        <small>订单号</small>
        <b class="is-num">{{ order.orderNo }}</b>
      </div>
      <div class="order-info__cell">
        <small>场次</small>
        <b>{{ showTime }}</b>
      </div>
      <div class="order-info__cell">
        <small>创建时间</small>
        <b class="is-num">{{ order.createdAt }}</b>
      </div>
      <div v-if="order.status === 1" class="order-info__cell">
        <small>支付时间</small>
        <b class="is-num">{{ PLACEHOLDER }}</b>
      </div>
      <div v-if="payChannelLabel" class="order-info__cell">
        <small>支付方式</small>
        <b>{{ payChannelLabel }}</b>
      </div>
      <div v-if="order.status === 2" class="order-info__cell">
        <small>取消时间</small>
        <b class="is-num">{{ PLACEHOLDER }}</b>
      </div>
      <div v-if="order.status === 3" class="order-info__cell">
        <small>退款时间</small>
        <b class="is-num">{{ PLACEHOLDER }}</b>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.order-info {
  padding-top: 18px;
}

.order-info__title {
  margin: 0 0 var(--tk-space-3);
  color: var(--tk-color-text);
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  letter-spacing: 0.5px;
}

.order-info__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  column-gap: var(--tk-space-6);
  margin: 0;
}

.order-info__cell {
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
}

@media (max-width: 768px) {
  .order-info__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
