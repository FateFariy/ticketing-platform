<script setup lang="ts">
import { ArrowLeft, Check, Close, WarningFilled } from '@element-plus/icons-vue'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import ImageWithFallback from '@/components/ImageWithFallback.vue'
import { formatPrice, formatPriceInteger, formatShowTime } from '@/utils/format'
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
} = useOrderConfirm()

const STEP_LABELS = ['锁定座位', '创建订单', '发起支付']
const STEP_DOING_LABELS = ['正在锁定座位…', '正在创建订单…', '正在发起支付…']
const FLOW_STATE_LABELS: Record<StepState, string> = {
  pending: '待处理',
  active: '进行中',
  done: '已完成',
  failed: '失败',
}

type ToastKind = 'soldout' | 'error'

const flowVisible = ref(false)
const toastVisible = ref(false)
const toastKind = ref<ToastKind>('error')
const toastMessage = ref('')
let flowHideTimer: ReturnType<typeof setTimeout> | undefined
let toastHideTimer: ReturnType<typeof setTimeout> | undefined

function flowStepClass(state: StepState | undefined): string {
  return `is-${state ?? 'pending'}`
}

/** 售罄与业务错误共用顶部消息提示，1.5 秒后自动收起 */
function showToast(kind: ToastKind, message = ''): void {
  toastKind.value = kind
  toastMessage.value = message
  toastVisible.value = true
  if (toastHideTimer) clearTimeout(toastHideTimer)
  toastHideTimer = setTimeout(() => {
    toastVisible.value = false
  }, 1500)
}

const submitLabel = computed(() => {
  if (!submitting.value) return orderNo.value ? '重新支付' : '提交并支付'
  const activeIndex = steps.value.findIndex((state) => state === 'active')
  if (activeIndex >= 0) return STEP_DOING_LABELS[activeIndex] ?? '正在处理…'
  if (steps.value.every((state) => state === 'done')) return '正在跳转第三方支付…'
  return '正在处理…'
})

watch(submitting, (value) => {
  if (flowHideTimer) clearTimeout(flowHideTimer)
  if (value) {
    flowVisible.value = true
    return
  }
  flowHideTimer = setTimeout(() => {
    flowVisible.value = false
  }, 420)
})

watch(soldoutTick, (tick) => {
  if (tick === 0) return
  showToast('soldout')
})

watch([errorKind, errorMessage], ([kind, message]) => {
  if (kind === '' || kind === 'soldout' || message === '') return
  showToast('error', message)
})

onUnmounted(() => {
  if (flowHideTimer) clearTimeout(flowHideTimer)
  if (toastHideTimer) clearTimeout(toastHideTimer)
})

function goBack(): void {
  const programId = String(router.currentRoute.value.query.programId ?? '')
  void router.push(programId ? `/programs/${programId}` : '/')
}

function goProfile(): void {
  void router.push('/profile')
}

function onTicketUsersChange(value: unknown): void {
  if (Array.isArray(value)) {
    setTicketUsers(value.filter((item): item is string => typeof item === 'string'))
  }
}

function onChannelChange(value: unknown): void {
  selectChannel(typeof value === 'string' ? value : '')
}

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

    <el-result v-else-if="failed" icon="error" title="信息加载失败" sub-title="请稍后重试">
      <template #extra>
        <el-button type="primary" @click="retry">重试</el-button>
      </template>
    </el-result>

    <template v-else>
      <div class="order-confirm__heading">
        <el-button class="order-confirm__back" circle aria-label="返回演出详情" @click="goBack">
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
        <h1 class="order-confirm__title">确认订单</h1>
      </div>

      <div class="order-confirm__columns">
        <el-card class="order-confirm__card" shadow="never">
          <div class="order-confirm__program">
            <div class="order-confirm__poster">
              <ImageWithFallback :src="imageUrl" fallback-icon-size="18px" />
            </div>
            <div class="order-confirm__program-info">
              <p class="order-confirm__program-title">{{ title }}</p>
              <p class="order-confirm__program-meta">
                {{ formatShowTime(showTime) }} · {{ venue }}
              </p>
            </div>
            <p class="order-confirm__unit-price">¥{{ formatPriceInteger(price) }} / 张</p>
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
              <div class="order-confirm__stepper">
                <el-button disabled aria-label="减少数量">−</el-button>
                <span class="order-confirm__stepper-value">1</span>
                <el-button disabled aria-label="增加数量">+</el-button>
              </div>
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
                  class="order-confirm__pill"
                >
                  {{ item.relName }}
                </el-checkbox>
              </el-checkbox-group>
              <el-button link class="order-confirm__add-user" @click="goProfile">
                + 添加购票人
              </el-button>
              <p v-if="ticketUsers.length === 0" class="order-confirm__hint">暂无可用购票人</p>
              <p v-else-if="selectedTicketUserIds.length === 0" class="order-confirm__hint">
                请至少选择一位购票人
              </p>
            </div>
          </div>

          <div class="order-confirm__row">
            <span class="order-confirm__label">支付方式</span>
            <el-radio-group
              :model-value="channel"
              class="order-confirm__channels"
              @change="onChannelChange"
            >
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
            <span class="order-confirm__payable">¥{{ formatPriceInteger(price) }}</span>
          </div>

          <div class="order-confirm__flow-slot">
            <div v-if="flowVisible" class="order-confirm__flow" aria-label="提交进度">
              <ol class="order-confirm__flow-steps">
                <li
                  v-for="(label, index) in STEP_LABELS"
                  :key="label"
                  class="order-confirm__flow-step"
                  :class="flowStepClass(steps[index])"
                >
                  <span class="order-confirm__flow-badge" aria-hidden="true">
                    <span v-if="steps[index] === 'active'" class="order-confirm__flow-spin"></span>
                    <el-icon v-else-if="steps[index] === 'done'"><Check /></el-icon>
                    <el-icon v-else-if="steps[index] === 'failed'"><Close /></el-icon>
                    <span v-else>{{ index + 1 }}</span>
                  </span>
                  <span class="order-confirm__flow-label">{{ label }}</span>
                  <span class="order-confirm__flow-state">
                    {{ FLOW_STATE_LABELS[steps[index] ?? 'pending'] }}
                  </span>
                </li>
              </ol>
            </div>
          </div>

          <el-button
            class="order-confirm__submit"
            type="primary"
            :disabled="!canSubmit"
            @click="submit"
          >
            {{ submitLabel }}
          </el-button>
          <p class="order-confirm__submit-hint">
            {{
              remain > 0 ? '提交后创建订单并跳转至支付页面，请按提示完成支付' : '当前票档暂无余量'
            }}
          </p>
        </el-card>
      </div>

      <p class="order-confirm__agreement">提交订单即表示同意《购票须知》与《退换政策》</p>
    </template>

    <Teleport to="body">
      <div
        v-if="toastVisible"
        class="tk-confirm-toast"
        :class="{ 'tk-confirm-toast--compact': toastKind === 'error' }"
        role="alert"
        aria-live="assertive"
      >
        <span
          class="tk-confirm-toast__icon"
          :class="{ 'tk-confirm-toast__icon--plain': toastKind === 'error' }"
          aria-hidden="true"
        >
          <el-icon><WarningFilled /></el-icon>
        </span>
        <div v-if="toastKind === 'soldout'" class="tk-confirm-toast__body">
          <p class="tk-confirm-toast__title">所选票档已售罄</p>
          <p class="tk-confirm-toast__desc">提交的瞬间，剩余座位被其他用户抢先买走了。</p>
        </div>
        <p v-else class="tk-confirm-toast__message">{{ toastMessage }}</p>
      </div>
    </Teleport>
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
  gap: var(--tk-space-4);
}

.order-confirm__back {
  flex: none;
  width: 24px;
  height: 24px;
  padding: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  transition:
    background-color 160ms ease,
    border-color 160ms ease,
    color 160ms ease;

  &:hover {
    color: var(--tk-color-accent);
    background: var(--tk-color-selected-soft);
    border-color: var(--tk-color-border);
  }
}

.order-confirm__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-page-title);
  font-weight: 600;
  line-height: 1.4;
}

.order-confirm__columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 360px;
  gap: var(--tk-space-10);
  align-items: stretch;
}

.order-confirm__card {
  border: 0;
  border-radius: var(--tk-radius-card);

  :deep(.el-card__body) {
    padding: var(--tk-space-6);
  }
}

.order-confirm__program {
  display: flex;
  align-items: center;
  gap: var(--tk-space-4);
  padding-bottom: var(--tk-space-6);
  border-bottom: 1px solid var(--tk-color-border);
}

.order-confirm__poster {
  flex: none;
  width: 72px;
  height: 96px;
  overflow: hidden;
  border-radius: 10px;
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
  font-size: var(--tk-font-chip);
}

.order-confirm__unit-price {
  flex: none;
  margin: 0;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-md);
  font-weight: 700;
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
  width: 100px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
}

.order-confirm__value {
  flex: 1;
  min-width: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 500;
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
  flex-wrap: wrap;
  align-items: center;
  gap: var(--tk-space-3);
  min-width: 0;
}

.order-confirm__stepper {
  display: flex;
  flex: none;
  align-items: center;
  width: 132px;
  height: 36px;
  overflow: hidden;
  background: var(--tk-color-pill-bg);
  border-radius: 18px;

  :deep(.el-button) {
    flex: none;
    width: 32px;
    height: 36px;
    padding: 0;
    color: var(--tk-color-text);
    font-size: var(--tk-font-md);
    background: transparent;
    border: 0;

    &.is-disabled {
      opacity: 1;
    }
  }
}

.order-confirm__stepper-value {
  flex: 1;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 600;
  text-align: center;
}

.order-confirm__ticket-users {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-2);
}

.order-confirm__pill {
  height: 32px;
  margin: 0;
  background: var(--tk-color-pill-bg);
  border: 0;
  border-radius: 16px;
  color: var(--tk-color-text-secondary);
  transition:
    background-color 160ms ease,
    color 160ms ease;

  &:focus-within {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }

  &.is-checked {
    background: var(--tk-color-selected-soft);
    color: var(--tk-color-accent);
  }

  :deep(.el-checkbox__input) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    opacity: 0;
  }

  :deep(.el-checkbox__label) {
    padding: 0 var(--tk-space-5);
    color: inherit;
    font-size: var(--tk-font-chip);
    line-height: 30px;
  }
}

.order-confirm__add-user {
  height: 32px;
  padding: 0;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-chip);
}

.order-confirm__channels {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  gap: var(--tk-space-2);
  min-width: 0;

  :deep(.el-radio-button__inner) {
    min-width: 146px;
    height: 32px;
    padding: 0 var(--tk-space-4);
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-chip);
    line-height: 30px;
    background: var(--tk-color-pill-bg);
    border: 0;
    border-radius: 16px;
    box-shadow: none;
    transition:
      background-color 160ms ease,
      color 160ms ease;
  }

  :deep(.el-radio-button:first-child .el-radio-button__inner),
  :deep(.el-radio-button:last-child .el-radio-button__inner) {
    border-radius: 16px;
  }

  :deep(.el-radio-button.is-active .el-radio-button__inner) {
    color: var(--tk-color-accent);
    background: var(--tk-color-selected-soft);
  }
}

.order-confirm__summary .order-confirm__row {
  padding: var(--tk-space-2) 0;
}

.order-confirm__summary-title {
  margin: 0 0 var(--tk-space-2);
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.order-confirm__amount {
  flex: none;
  padding-left: var(--tk-space-4);
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}

.order-confirm__amount--discount {
  color: var(--tk-color-success);
}

.order-confirm__divider {
  height: 1px;
  margin: var(--tk-space-4) 0;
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

.order-confirm__flow-slot {
  height: 64px;
  margin-top: var(--tk-space-2);
}

.order-confirm__flow {
  padding: var(--tk-space-2) var(--tk-space-3);
  background: var(--tk-color-field);
  border: 1px solid var(--tk-color-field-border);
  border-radius: var(--tk-radius-md);
  animation: order-confirm-flow-in 200ms ease backwards;
}

.order-confirm__flow-steps {
  display: flex;
  margin: 0;
  padding: 0;
  list-style: none;
}

.order-confirm__flow-step {
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-1);
  color: var(--tk-color-text-muted);
  transition: color 180ms ease;

  + .order-confirm__flow-step::before {
    position: absolute;
    top: 9px;
    left: -50%;
    width: 100%;
    height: 1px;
    content: '';
    background: var(--tk-color-border);
    transition: background-color 180ms ease;
  }

  &.is-active {
    color: var(--tk-color-primary);

    .order-confirm__flow-badge {
      color: var(--tk-color-primary);
      background: var(--tk-color-selected-soft);
      border-color: var(--tk-color-primary);
    }

    .order-confirm__flow-spin {
      display: block;
    }
  }

  &.is-done {
    color: var(--tk-color-success);

    .order-confirm__flow-badge {
      color: var(--tk-color-on-primary);
      background: var(--tk-color-success);
      border-color: var(--tk-color-success);
    }

    + .order-confirm__flow-step::before {
      background: var(--tk-color-success);
    }
  }

  &.is-failed {
    color: var(--tk-color-danger);

    .order-confirm__flow-badge {
      color: var(--tk-color-danger);
      background: var(--tk-color-danger-soft);
      border-color: var(--tk-color-danger);
    }
  }
}

.order-confirm__flow-badge {
  position: relative;
  z-index: 1;
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 1;
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: 999px;
  transition:
    background-color 180ms ease,
    border-color 180ms ease,
    color 180ms ease;

  :deep(.el-icon) {
    font-size: 12px;
  }
}

.order-confirm__flow-label {
  font-size: var(--tk-font-xs);
  line-height: 18px;
  white-space: nowrap;
}

.order-confirm__flow-state {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: -1px;
  padding: 0;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.order-confirm__flow-spin {
  display: none;
  width: 12px;
  height: 12px;
  border: 2px solid var(--tk-color-primary-light);
  border-top-color: var(--tk-color-primary);
  border-radius: 999px;
  animation: order-confirm-spin 720ms linear infinite;
}

@keyframes order-confirm-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes order-confirm-flow-in {
  from {
    opacity: 0;
    translate: 0 4px;
  }
}

.order-confirm__submit.el-button--primary {
  width: 100%;
  height: 48px;
  margin-top: var(--tk-space-4);
  color: var(--tk-color-on-primary);
  font-size: var(--tk-font-action);
  font-weight: 500;
  background: var(--tk-color-primary);
  border: 0;
  border-radius: var(--tk-radius-sm);
  transition:
    background-color 160ms ease,
    color 160ms ease;

  &:hover,
  &:focus {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-accent);
  }

  &.is-disabled,
  &.is-disabled:hover,
  &.is-disabled:focus {
    color: var(--tk-color-text-muted);
    background: var(--tk-color-disabled-bg);
    border-color: var(--tk-color-disabled-bg);
    opacity: 1;
  }
}

.order-confirm__submit-hint {
  margin: var(--tk-space-2) 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  text-align: center;
}

.order-confirm__agreement {
  margin: calc(50px - var(--tk-space-5)) 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  text-align: center;
}

@media (prefers-reduced-motion: no-preference) {
  .tk-confirm-toast {
    animation: order-confirm-toast-in 240ms cubic-bezier(0.16, 1, 0.3, 1) backwards;
  }
}

@media (prefers-reduced-motion: reduce) {
  .order-confirm__flow-spin {
    animation-duration: 1.6s;
  }
}

@keyframes order-confirm-toast-in {
  from {
    opacity: 0;
    translate: 0 -8px;
  }
}

@media (max-width: 1024px) {
  .order-confirm__columns {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>

<style lang="scss">
.tk-confirm-toast {
  position: fixed;
  top: 96px;
  left: 50%;
  z-index: 40;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 420px;
  padding: 12px 14px;
  background: var(--tk-color-toast-bg);
  border: 1px solid var(--tk-color-toast-border);
  border-radius: var(--tk-radius-md);
  box-shadow: 0 12px 32px rgb(23 18 14 / 14%);
  transform: translateX(-50%);

  &--compact {
    align-items: center;
    width: auto;
    min-width: 240px;
    max-width: 420px;
  }
}

.tk-confirm-toast__icon {
  display: grid;
  flex: none;
  place-items: center;
  width: 28px;
  height: 28px;
  color: var(--tk-color-danger);
  font-size: 16px;
  background: var(--tk-color-danger-soft);
  border-radius: 999px;

  &--plain {
    color: var(--tk-color-text);
    background: transparent;
  }
}

.tk-confirm-toast__body {
  flex: 1;
  min-width: 0;
}

.tk-confirm-toast__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 600;
  line-height: 21px;
}

.tk-confirm-toast__desc {
  margin: 4px 0 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  line-height: 18px;
}

.tk-confirm-toast__message {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  line-height: 21px;
}
</style>
