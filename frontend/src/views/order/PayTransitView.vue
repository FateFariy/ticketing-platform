<script lang="ts" setup>
import {onMounted, ref} from 'vue'
import {useRoute, useRouter} from 'vue-router'

import {payOrder} from '@/api/order'

const route = useRoute()
const router = useRouter()

/** 从订单列表/详情发起支付时的默认渠道，与确认订单页默认渠道一致 */
const DEFAULT_CHANNEL = 'alipay'

const failedMessage = ref('')

async function initiatePay(): Promise<void> {
  const orderNo = String(route.params.orderNo ?? '')
  if (!orderNo) {
    failedMessage.value = '订单号无效，请返回重试'
    return
  }
  failedMessage.value = ''
  try {
    const resp = await payOrder(orderNo, {channel: DEFAULT_CHANNEL})
    if (!resp.payUrl) {
      failedMessage.value = '支付发起失败，请稍后重试'
      return
    }
    window.location.assign(resp.payUrl)
  } catch {
    failedMessage.value = '支付发起失败，请稍后重试'
  }
}

function goDetail(): void {
  void router.push(`/orders/${String(route.params.orderNo ?? '')}`)
}

onMounted(() => {
  void initiatePay()
})
</script>

<template>
  <section class="pay-transit">
    <el-result v-if="failedMessage" icon="error" title="支付发起失败" :sub-title="failedMessage">
      <template #extra>
        <el-button type="primary" @click="initiatePay">重试</el-button>
        <el-button @click="goDetail">查看订单</el-button>
      </template>
    </el-result>
    <p v-else class="pay-transit__hint">正在跳转支付页面...</p>
  </section>
</template>

<style lang="scss" scoped>
.pay-transit {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 320px;

  &__hint {
    color: var(--tk-color-text-secondary);
    font-size: 14px;
  }
}
</style>
