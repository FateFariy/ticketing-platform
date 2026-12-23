<script setup lang="ts">
import { Check, Close, WarningFilled } from '@element-plus/icons-vue'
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

const programMeta = computed<string>(() => {
  return [formatShowTime(showTime.value), venue.value].filter(Boolean).join(' · ')
})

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
        <button type="button" class="order-confirm__back" aria-label="返回演出详情" @click="goBack">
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
        <div class="order-confirm__heading-text">
          <h1 class="order-confirm__title">确认订单</h1>
          <div class="order-confirm__kicker">Checkout</div>
        </div>
      </div>

      <div class="order-confirm__columns">
        <section class="order-confirm__card" aria-label="订单信息">
          <div class="order-confirm__program">
            <div class="order-confirm__poster">
              <ImageWithFallback :src="imageUrl" fallback-icon-size="18px" />
            </div>
            <div class="order-confirm__program-info">
              <p class="order-confirm__program-title">{{ title }}</p>
              <p class="order-confirm__program-meta">{{ programMeta }}</p>
            </div>
            <p class="order-confirm__unit-price">
              ¥{{ formatPriceInteger(price) }}<small>/ 张</small>
            </p>
          </div>

          <div class="order-confirm__hairline"></div>

          <div class="order-confirm__kv">
            <span class="order-confirm__label">场次</span>
            <span class="order-confirm__value">{{ formatShowTime(showTime) }}</span>
          </div>
          <div class="order-confirm__kv">
            <span class="order-confirm__label">票档</span>
            <span class="order-confirm__value">{{ categoryName }}</span>
          </div>
          <div class="order-confirm__kv">
            <span class="order-confirm__label">购买数量</span>
            <div class="order-confirm__quantity">
              <div class="order-confirm__stepper">
                <el-button disabled aria-label="减少数量">−</el-button>
                <span class="order-confirm__stepper-value">1</span>
                <el-button disabled aria-label="增加数量">+</el-button>
              </div>
              <span v-if="limitPerUser > 0" class="order-confirm__limit">
                每位用户限购 {{ limitPerUser }} 张
              </span>
            </div>
          </div>

          <div class="order-confirm__hairline"></div>

          <div class="order-confirm__kv">
            <span class="order-confirm__label">购票人</span>
            <div class="order-confirm__picks">
              <el-checkbox-group
                :model-value="selectedTicketUserIds"
                class="order-confirm__ticket-users"
                @change="onTicketUsersChange"
              >
                <el-checkbox
                  v-for="item in ticketUsers"
                  :key="item.id"
                  :value="item.id"
                  class="order-confirm__pick"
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

          <div class="order-confirm__hairline"></div>

          <div class="order-confirm__kv">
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
        </section>

        <aside class="order-confirm__card order-confirm__summary" aria-label="金额明细">
          <div class="order-confirm__sum-head">
            <h2 class="order-confirm__summary-title">金额明细</h2>
            <span class="order-confirm__summary-en">SUMMARY</span>
          </div>
          <div class="order-confirm__sum-row">
            <span>票价 × 1</span>
            <span class="order-confirm__sum-money">¥{{ formatPrice(price) }}</span>
          </div>
          <div class="order-confirm__sum-row">
            <span>服务费</span>
            <span class="order-confirm__sum-money">¥0.00</span>
          </div>
          <div class="order-confirm__sum-row">
            <span>优惠</span>
            <span class="order-confirm__sum-money is-discount">−¥0.00</span>
          </div>
          <div class="order-confirm__hairline order-confirm__hairline--tight"></div>
          <div class="order-confirm__sum-total">
            <span class="order-confirm__payable-label">应付金额</span>
            <span class="order-confirm__payable">¥{{ formatPriceInteger(price) }}</span>
          </div>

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

          <el-button
            class="order-confirm__submit"
            type="primary"
            :disabled="!canSubmit"
            @click="submit"
          >
            {{ submitLabel }}
          </el-button>
          <p class="order-confirm__submit-note">
            {{
              remain > 0 ? '提交后创建订单并跳转至支付页面，请按提示完成支付' : '当前票档暂无余量'
            }}
          </p>
        </aside>
      </div>

      <p class="order-confirm__terms">
        提交订单即表示同意<a class="order-confirm__terms-link" href="#">《购票须知》</a>与<a
          class="order-confirm__terms-link"
          href="#"
          >《退换政策》</a
        >
      </p>
    </template>

    <Teleport to="body">
      <div
        v-if="toastVisible"
        class="tk-confirm-toast"
        :class="{ 'tk-confirm-toast--compact': toastKind === 'error' }"
        role="alert"
        aria-live="assertive"
      >
        <span class="tk-confirm-toast__icon" aria-hidden="true">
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
}

.order-confirm__state {
  padding: calc(var(--tk-space-8) * 2) 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-md);
  text-align: center;
}

.order-confirm__heading {
  display: flex;
  gap: var(--tk-space-4);
  align-items: center;
}

.order-confirm__back {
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

.order-confirm__heading-text {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

.order-confirm__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-detail-title);
  font-weight: 900;
  letter-spacing: 1px;
  line-height: 1.25;
}

.order-confirm__kicker {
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

.order-confirm__columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 400px;
  gap: var(--tk-space-10);
  align-items: stretch;
  margin-top: 22px;
}

.order-confirm__card {
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);

  :deep(.el-card__body) {
    padding: 24px 24px 22px;
  }
}

.order-confirm__program {
  display: flex;
  gap: var(--tk-space-4);
  align-items: center;
}

.order-confirm__poster {
  flex: none;
  width: 72px;
  height: 96px;
  overflow: hidden;
  background: var(--tk-color-ink);
  border-radius: var(--tk-radius-tag);
}

.order-confirm__program-info {
  flex: 1;
  min-width: 0;
}

.order-confirm__program-title {
  overflow: hidden;
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-card-title-lg);
  font-weight: 600;
  line-height: 26px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.order-confirm__program-meta {
  overflow: hidden;
  margin: 4px 0 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
  line-height: 20px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.order-confirm__unit-price {
  flex: none;
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-price-lg);
  font-variant-numeric: tabular-nums;
  font-weight: 700;
  white-space: nowrap;

  small {
    margin-left: 2px;
    color: var(--tk-color-text-muted);
    font-family: var(--tk-font-sans);
    font-size: var(--tk-font-xs);
    font-weight: 400;
  }
}

.order-confirm__hairline {
  height: 1px;
  margin: 18px 0;
  background: var(--tk-color-border);

  &--tight {
    margin: 18px 0 14px;
  }
}

.order-confirm__kv {
  display: flex;
  gap: 0;
  align-items: center;
  min-height: 28px;

  & + & {
    margin-top: 10px;
  }
}

.order-confirm__label {
  flex: none;
  width: 92px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
  letter-spacing: 0.5px;
}

.order-confirm__value {
  min-width: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 500;
}

.order-confirm__quantity,
.order-confirm__picks {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  min-width: 0;
}

.order-confirm__stepper {
  display: flex;
  flex: none;
  align-items: center;
  width: 132px;
  height: 36px;
  overflow: hidden;
  background: var(--tk-color-field);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);

  :deep(.el-button) {
    flex: none;
    width: 32px;
    height: 100%;
    padding: 0;
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-md);
    background: transparent;
    border: 0;

    &.is-disabled {
      color: var(--tk-color-text-secondary);
      opacity: 1;
    }
  }
}

.order-confirm__stepper-value {
  flex: 1;
  color: var(--tk-color-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-action);
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  text-align: center;
}

.order-confirm__limit {
  margin-left: 6px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.order-confirm__hint {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.order-confirm__ticket-users {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.order-confirm__pick {
  height: 34px;
  margin: 0;
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  transition:
    background-color 0.16s ease,
    border-color 0.16s ease,
    color 0.16s ease;

  &:hover {
    color: var(--tk-color-text);
  }

  &:focus-within {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }

  &.is-checked {
    color: var(--tk-color-paper);
    background: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
    font-weight: 500;
  }

  :deep(.el-checkbox__input) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    opacity: 0;
  }

  :deep(.el-checkbox__label) {
    padding: 0 var(--tk-space-4);
    color: inherit;
    font-size: var(--tk-font-chip);
    line-height: 32px;
  }
}

.order-confirm__add-user {
  height: 32px;
  padding: 0 4px;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-chip);
  font-weight: 500;
  border-bottom: 1px solid transparent;

  &:hover {
    color: var(--tk-color-primary);
    border-color: var(--tk-color-primary);
  }
}

.order-confirm__channels {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;

  :deep(.el-radio-button__inner) {
    min-width: 0;
    height: 34px;
    padding: 0 var(--tk-space-4);
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-chip);
    line-height: 32px;
    background: var(--tk-color-surface);
    border: 1px solid var(--tk-color-border);
    border-radius: var(--tk-radius-sm);
    box-shadow: none;
    transition:
      background-color 0.16s ease,
      border-color 0.16s ease,
      color 0.16s ease;
  }

  :deep(.el-radio-button:not(:first-child) .el-radio-button__inner) {
    border-left: 1px solid var(--tk-color-border);
    border-radius: var(--tk-radius-sm);
  }

  :deep(.el-radio-button.is-active .el-radio-button__inner) {
    color: var(--tk-color-paper);
    font-weight: 500;
    background: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
  }
}

.order-confirm__summary {
  display: flex;
  flex-direction: column;

  :deep(.el-card__body) {
    display: flex;
    flex: 1;
    flex-direction: column;
  }
}

.order-confirm__sum-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}

.order-confirm__summary-title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
  letter-spacing: 0.5px;
}

.order-confirm__summary-en {
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-overline);
  letter-spacing: 1.8px;
}

.order-confirm__sum-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-top: 14px;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
}

.order-confirm__sum-money {
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-variant-numeric: tabular-nums;
  font-weight: 500;
  white-space: nowrap;

  &.is-discount {
    color: var(--tk-color-success);
  }
}

.order-confirm__sum-total {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 4px;
}

.order-confirm__payable-label {
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 500;
}

.order-confirm__payable {
  color: var(--tk-color-text);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-amount);
  font-variant-numeric: tabular-nums;
  font-weight: 700;
  letter-spacing: -0.5px;
  white-space: nowrap;
}

.order-confirm__flow {
  margin-top: var(--tk-space-4);
  padding: 9px var(--tk-space-3);
  background: var(--tk-color-paper);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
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
  gap: 2px;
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
      background: var(--tk-color-confirming-bg);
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
      background: var(--tk-color-ok-border);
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
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 1;
  background: var(--tk-color-surface);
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
  font-size: var(--tk-font-badge);
  line-height: 17px;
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
  width: 11px;
  height: 11px;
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
  margin-top: auto;
  color: var(--tk-color-on-primary);
  font-size: var(--tk-font-action);
  font-weight: 600;
  letter-spacing: 0.5px;
  background: var(--tk-color-primary);
  border: 0;
  border-radius: var(--tk-radius-sm);
  transition:
    background-color 0.16s,
    color 0.16s;

  &:hover,
  &:focus {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary-dark);
  }

  &.is-disabled,
  &.is-disabled:hover,
  &.is-disabled:focus {
    color: var(--tk-color-text-muted);
    background: var(--tk-color-disabled-bg);
    border-color: var(--tk-color-disabled-bg);
    cursor: default;
    opacity: 1;
  }
}

.order-confirm__submit-note {
  margin: var(--tk-space-3) 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  line-height: 1.6;
  text-align: center;
}

.order-confirm__terms {
  margin: 18px 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  text-align: center;
}

.order-confirm__terms-link {
  color: var(--tk-color-text-secondary);
  border-bottom: 1px solid var(--tk-color-border);

  &:hover {
    color: var(--tk-color-primary);
    border-color: var(--tk-color-primary);
  }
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

  .order-confirm__submit.el-button--primary {
    margin-top: var(--tk-space-5);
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
  background: var(--tk-color-danger-toast-bg);
  border: 1px solid var(--tk-color-danger);
  border-radius: var(--tk-radius-sm);
  box-shadow: var(--tk-shadow-panel);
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
