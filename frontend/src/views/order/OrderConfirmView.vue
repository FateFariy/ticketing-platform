<script setup lang="ts">
import { ArrowLeft, Check, Loading, WarningFilled } from '@element-plus/icons-vue'
import { h, watch } from 'vue'
import { useRouter } from 'vue-router'

import { formatPrice, formatShowTime } from '@/utils/format'
import { CHANNEL_OPTIONS, useOrderConfirm, type StepState } from './composables/useOrderConfirm'

const router = useRouter()
const {
  loading,
  notFound,
  failed,
  title,
  imageUrl,
  showTime,
  venue,
  categoryName,
  price,
  limitPerUser,
  ticketUsers,
  selectedTicketUserIds,
  channel,
  remain,
  canSubmit,
  submitting,
  steps,
  errorKind,
  errorMessage,
  soldoutTick,
  orderNo,
  load,
  retry,
  setTicketUsers,
  selectChannel,
  submit,
  retryPay,
  cancel,
} = useOrderConfirm()

const STEP_LABELS = ['锁定座位', '创建订单', '发起支付']

function stepStatus(state: StepState | undefined): 'wait' | 'process' | 'success' | 'error' {
  switch (state) {
    case 'active':
      return 'process'
    case 'done':
      return 'success'
    case 'failed':
      return 'error'
    default:
      return 'wait'
  }
}

function stepIcon(state: StepState | undefined) {
  if (state === 'active') return Loading
  if (state === 'done') return Check
  if (state === 'failed') return WarningFilled
  return undefined
}

function goBack(): void {
  const programId = String(router.currentRoute.value.query.programId ?? '')
  void router.push(programId ? `/programs/${programId}` : '/')
}

function onTicketUsersChange(value: unknown): void {
  if (Array.isArray(value)) {
    setTicketUsers(value.filter((item): item is string => typeof item === 'string'))
  }
}

function onChannelChange(value: unknown): void {
  selectChannel(typeof value === 'string' ? value : '')
}

watch(soldoutTick, (tick) => {
  if (tick === 0) return
  ElMessage({
    customClass: 'confirm-soldout-message',
    duration: 1500,
    showClose: false,
    message: h('div', { class: 'confirm-soldout-body' }, [
      h('p', { class: 'confirm-soldout-title' }, '所选票档已售罄'),
      h('p', { class: 'confirm-soldout-desc' }, '提交的瞬间，剩余座位被其他用户抢先买走了。'),
    ]),
  })
})

void load()
</script>

<template>
  <div class="order-confirm">
    <div v-if="loading" class="order-confirm__state">加载中…</div>

    <el-result
      v-else-if="notFound"
      icon="warning"
      title="购票信息不存在"
      sub-title="节目或票档已不可用，请返回演出详情重新选择"
    >
      <template #extra>
        <el-button type="primary" @click="goBack">返回演出详情</el-button>
      </template>
    </el-result>

    <el-result
      v-else-if="failed"
      icon="error"
      title="信息加载失败"
      sub-title="请稍后重试"
    >
      <template #extra>
        <el-button type="primary" @click="retry">重试</el-button>
      </template>
    </el-result>

    <template v-else>
      <div class="order-confirm__heading">
        <el-button class="order-confirm__back" circle :aria-label="'返回演出详情'" @click="goBack">
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
        <h1 class="order-confirm__title">确认订单</h1>
      </div>

      <div class="order-confirm__columns">
        <el-card class="order-confirm__card" shadow="never">
          <div class="order-confirm__program">
            <el-image class="order-confirm__poster" :src="imageUrl" fit="cover" alt="">
              <template #error>
                <div class="order-confirm__poster-placeholder" aria-hidden="true"></div>
              </template>
            </el-image>
            <div class="order-confirm__program-info">
              <p class="order-confirm__program-title">{{ title }}</p>
              <p class="order-confirm__program-meta">{{ formatShowTime(showTime) }} · {{ venue }}</p>
            </div>
            <p class="order-confirm__unit-price">¥{{ formatPrice(price) }} / 张</p>
          </div>

          <div class="order-confirm__row">
            <span class="order-confirm__label">场次</span>
            <span class="order-confirm__value">{{ formatShowTime(showTime) }}</span>
          </div>
          <div class="order-confirm__row">
            <span class="order-confirm__label">票档</span>
            <span class="order-confirm__value">{{ categoryName }}</span>
          </div>

          <div class="order-confirm__row">
            <span class="order-confirm__label">购买数量</span>
            <div class="order-confirm__quantity">
              <el-button-group>
                <el-button disabled aria-label="减少数量">−</el-button>
                <el-button disabled class="order-confirm__quantity-value">1</el-button>
                <el-button disabled aria-label="增加数量">+</el-button>
              </el-button-group>
              <span v-if="limitPerUser > 0" class="order-confirm__hint">
                每位用户限购 {{ limitPerUser }} 张
              </span>
            </div>
          </div>

          <div class="order-confirm__row">
            <span class="order-confirm__label">购票人</span>
            <div class="order-confirm__picker">
              <el-checkbox-group
                :model-value="selectedTicketUserIds"
                class="order-confirm__ticket-users"
                @change="onTicketUsersChange"
              >
                <el-checkbox
                  v-for="item in ticketUsers"
                  :key="item.id"
                  :value="item.id"
                  border
                  class="order-confirm__pill"
                >
                  {{ item.relName }}
                </el-checkbox>
              </el-checkbox-group>
              <p v-if="ticketUsers.length === 0" class="order-confirm__hint">暂无可用购票人</p>
              <p v-else-if="selectedTicketUserIds.length === 0" class="order-confirm__hint">
                请至少选择一位购票人
              </p>
            </div>
          </div>

          <div class="order-confirm__row">
            <span class="order-confirm__label">支付方式</span>
            <el-radio-group :model-value="channel" class="order-confirm__channels" @change="onChannelChange">
              <el-radio-button
                v-for="option in CHANNEL_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </el-radio-button>
            </el-radio-group>
          </div>
        </el-card>

        <el-card class="order-confirm__card order-confirm__summary" shadow="never">
          <h2 class="order-confirm__summary-title">金额明细</h2>
          <div class="order-confirm__row">
            <span class="order-confirm__value">票价 × 1</span>
            <span class="order-confirm__amount">¥{{ formatPrice(price) }}</span>
          </div>
          <div class="order-confirm__row">
            <span class="order-confirm__value">服务费</span>
            <span class="order-confirm__amount">¥0.00</span>
          </div>
          <div class="order-confirm__row">
            <span class="order-confirm__value">优惠</span>
            <span class="order-confirm__amount order-confirm__amount--discount">−¥0.00</span>
          </div>
          <div class="order-confirm__divider"></div>
          <div class="order-confirm__row">
            <span class="order-confirm__payable-label">应付金额</span>
            <span class="order-confirm__payable">¥{{ formatPrice(price) }}</span>
          </div>

          <div class="order-confirm__flow">
            <el-steps :active="-1" align-center finish-status="success">
              <el-step
                v-for="(label, index) in STEP_LABELS"
                :key="label"
                :title="label"
                :status="stepStatus(steps[index])"
              >
                <template #icon>
                  <el-icon v-if="stepIcon(steps[index])" :class="{ 'is-loading': steps[index] === 'active' }">
                    <component :is="stepIcon(steps[index])" />
                  </el-icon>
                  <span v-else class="order-confirm__step-num">{{ index + 1 }}</span>
                </template>
              </el-step>
            </el-steps>
          </div>

          <el-alert
            v-if="errorKind === 'inline' || errorKind === 'generic' || errorKind === 'payment'"
            class="order-confirm__alert"
            :title="errorMessage"
            type="warning"
            show-icon
            :closable="false"
          />
          <div v-if="errorKind === 'payment'" class="order-confirm__payment-actions">
            <el-button size="small" @click="retryPay">换渠道重试</el-button>
            <el-button size="small" @click="cancel">取消订单</el-button>
          </div>

          <el-button
            class="order-confirm__submit"
            type="primary"
            :loading="submitting"
            :disabled="!canSubmit"
            @click="submit"
          >
            {{ orderNo ? '重新支付' : '提交并支付' }}
          </el-button>
          <p class="order-confirm__submit-hint">
            {{ remain > 0 ? '提交后创建订单并跳转至支付页面，请按提示完成支付' : '当前票档暂无余量' }}
          </p>
        </el-card>
      </div>
    </template>
  </div>
</template>

<style scoped lang="scss">
.order-confirm {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
}

.order-confirm__state {
  padding: calc(var(--tk-space-8) * 2) 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-md);
  text-align: center;
}

.order-confirm__heading {
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
}

.order-confirm__back {
  color: var(--tk-color-text-secondary);
  border-color: var(--tk-color-border);
}

.order-confirm__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-lg);
  font-weight: 600;
}

.order-confirm__columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 360px;
  gap: var(--tk-space-6);
  align-items: start;
}

.order-confirm__card {
  border-color: var(--tk-color-border);
  border-radius: var(--tk-radius-md);
}

.order-confirm__program {
  display: flex;
  align-items: center;
  gap: var(--tk-space-4);
  padding-bottom: var(--tk-space-4);
  border-bottom: 1px solid var(--tk-color-border);
}

.order-confirm__poster {
  flex: none;
  width: 72px;
  height: 96px;
  border-radius: var(--tk-radius-sm);
}

.order-confirm__poster-placeholder {
  width: 100%;
  height: 100%;
  background: var(--tk-gradient-brand);
  border-radius: var(--tk-radius-sm);
}

.order-confirm__program-info {
  flex: 1;
  min-width: 0;
}

.order-confirm__program-title {
  margin: 0 0 var(--tk-space-2);
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.order-confirm__program-meta {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
}

.order-confirm__unit-price {
  flex: none;
  margin: 0;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-price);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.order-confirm__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-4);
  padding: var(--tk-space-3) 0;
}

.order-confirm__label {
  flex: none;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

.order-confirm__value {
  flex: 1;
  min-width: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
}

.order-confirm__hint {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.order-confirm__quantity,
.order-confirm__picker {
  display: flex;
  flex: 1;
  align-items: center;
  gap: var(--tk-space-4);
  min-width: 0;
}

.order-confirm__quantity-value {
  min-width: 56px;
}

.order-confirm__ticket-users,
.order-confirm__channels {
  flex-wrap: wrap;
  gap: var(--tk-space-2);
}

.order-confirm__pill {
  margin: 0;
}

.order-confirm__summary-title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.order-confirm__amount {
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.order-confirm__amount--discount {
  color: var(--tk-color-success);
}

.order-confirm__divider {
  height: 1px;
  margin: var(--tk-space-2) 0;
  background: var(--tk-color-border);
}

.order-confirm__payable-label {
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 500;
}

.order-confirm__payable {
  color: var(--tk-color-primary);
  font-size: var(--tk-font-xl);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.order-confirm__flow {
  margin-top: var(--tk-space-5);
  padding: var(--tk-space-2);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.order-confirm__step-num {
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-badge);
  border: 1px solid var(--tk-color-border);
  border-radius: 50%;
  background: var(--tk-color-surface);
}

.order-confirm__alert {
  margin-top: var(--tk-space-4);
}

.order-confirm__payment-actions {
  display: flex;
  gap: var(--tk-space-2);
  margin-top: var(--tk-space-2);
}

.order-confirm__submit {
  width: 100%;
  height: 48px;
  margin-top: var(--tk-space-4);
  font-size: var(--tk-font-action);
}

.order-confirm__submit-hint {
  margin: var(--tk-space-2) 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  text-align: center;
}

@media (max-width: 1024px) {
  .order-confirm__columns {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>

<style lang="scss">
.confirm-soldout-body {
  min-width: 240px;
}

.confirm-soldout-title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 600;
}

.confirm-soldout-desc {
  margin: var(--tk-space-1) 0 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
}

.confirm-soldout-message {
  background: var(--tk-color-surface);
  border-color: var(--tk-color-border);
}
</style>
