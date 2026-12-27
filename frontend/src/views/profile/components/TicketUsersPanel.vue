<script lang="ts" setup>
import {computed, ref} from 'vue'

import type {TicketUserItem} from '@/api/types/user'

import {idTypeLabel, maskIdNumber} from '../utils/profileFormat'

interface Props {
  ticketUsers: TicketUserItem[]
  failed: boolean
  deleteError: string
  /** 当前账号真实姓名，购票人同名时标记为本人 */
  selfName: string
}

const props = defineProps<Props>()

const emit = defineEmits<{
  retry: []
  add: []
  delete: [ticketUserId: string]
  clearDeleteError: []
}>()

/** 默认展示上限 */
const DEFAULT_LIMIT = 4

const expanded = ref(false)

/** 当前处于行内二次确认的购票人 */
const confirmingId = ref<string | null>(null)

const visibleUsers = computed(() =>
  expanded.value ? props.ticketUsers : props.ticketUsers.slice(0, DEFAULT_LIMIT),
)
const canExpand = computed(() => props.ticketUsers.length > DEFAULT_LIMIT)

function toggleExpanded(): void {
  expanded.value = !expanded.value
}

function isSelf(relName: string): boolean {
  return props.selfName !== '' && relName === props.selfName
}

/** 点击删除先切换为行内二次确认，并清空上一次失败提示 */
function askDelete(ticketUserId: string): void {
  emit('clearDeleteError')
  confirmingId.value = ticketUserId
}

function onConfirm(ticketUserId: string): void {
  confirmingId.value = null
  emit('delete', ticketUserId)
}

function onCancel(): void {
  confirmingId.value = null
  emit('clearDeleteError')
}
</script>

<template>
  <section aria-labelledby="ticket-users-title" class="ticket-users">
    <div class="ticket-users__head">
      <h2 id="ticket-users-title" class="ticket-users__title">
        购票人<span class="ticket-users__count">共 {{ ticketUsers.length }} 位</span>
      </h2>
      <div class="ticket-users__tools">
        <button
          v-if="canExpand"
          :aria-expanded="expanded"
          class="ticket-users__toggle"
          type="button"
          @click="toggleExpanded"
        >
          {{ expanded ? '收起' : `展开全部 ${ticketUsers.length} 位` }}
        </button>
        <button class="ticket-users__add" type="button" @click="emit('add')">+ 新增购票人</button>
      </div>
    </div>

    <div v-if="failed" class="ticket-users__state">
      <span>加载失败，请稍后重试</span>
      <button class="ticket-users__retry" type="button" @click="emit('retry')">重试</button>
    </div>

    <div v-else-if="ticketUsers.length === 0" class="ticket-users__state">
      <span>还没有购票人</span>
      <span>添加后购票时可直接选择，无需重复填写证件信息</span>
    </div>

    <div v-else class="ticket-users__body">
      <p v-if="deleteError" class="ticket-users__error" role="alert">{{ deleteError }}</p>

      <div class="ticket-users__table">
        <div class="ticket-users__cols ticket-users__thead" role="row">
          <span>#</span>
          <span>姓名</span>
          <span>证件类型</span>
          <span>证件号码</span>
          <span class="ticket-users__op-head">操作</span>
        </div>

        <div class="ticket-users__rows">
          <div
            v-for="(item, index) in visibleUsers"
            :key="item.id"
            class="ticket-users__cols ticket-users__row"
            role="row"
          >
            <span class="ticket-users__idx">{{ String(index + 1).padStart(2, '0') }}</span>
            <span class="ticket-users__name">
              {{ item.relName }}
              <span v-if="isSelf(item.relName)" class="ticket-users__self">本人</span>
            </span>
            <span class="ticket-users__type">{{ idTypeLabel(item.idType) }}</span>
            <span class="ticket-users__no">{{ maskIdNumber(item.idNumber) }}</span>
            <span class="ticket-users__op">
              <template v-if="confirmingId === item.id">
                <span class="ticket-users__confirm">删除 {{ item.relName }}？</span>
                <button class="ticket-users__op-btn" type="button" @click="onCancel">取消</button>
                <button
                  class="ticket-users__op-btn is-danger"
                  type="button"
                  @click="onConfirm(item.id)"
                >
                  删除
                </button>
              </template>
              <button
                v-else
                class="ticket-users__op-btn"
                type="button"
                @click="askDelete(item.id)"
              >
                删除
              </button>
            </span>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style lang="scss" scoped>
.ticket-users {
  display: flex;
  flex-direction: column;
  margin-top: 20px;
  overflow: hidden;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.ticket-users__head {
  display: flex;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: space-between;
  padding: 18px var(--tk-space-6) 10px;
}

.ticket-users__title {
  display: inline-flex;
  align-items: baseline;
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
  line-height: 24px;
  letter-spacing: 0.3px;
}

.ticket-users__count {
  margin-left: 8px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-weight: 400;
  line-height: 18px;
}

.ticket-users__tools {
  display: flex;
  flex: none;
  gap: 10px;
  align-items: center;
}

.ticket-users__toggle {
  padding: 0;
  color: var(--tk-color-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  line-height: 18px;
  background: none;
  border: 0;
  cursor: pointer;

  &:hover {
    color: var(--tk-color-primary-dark);
  }
}

.ticket-users__add {
  display: inline-flex;
  align-items: center;
  height: 30px;
  padding: 0 var(--tk-space-3);
  color: var(--tk-color-paper);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  background: var(--tk-color-ink);
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 0.16s,
  color 0.16s;

  &:hover {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);
  }
}

.ticket-users__state {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 160px;
  align-items: center;
  justify-content: center;
  padding: var(--tk-space-8) var(--tk-space-6);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
  line-height: 20px;
}

.ticket-users__retry {
  padding: var(--tk-space-2) var(--tk-space-4);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.ticket-users__body {
  display: flex;
  flex-direction: column;
}

.ticket-users__error {
  margin: 0 var(--tk-space-6) var(--tk-space-2);
  padding: 8px 12px;
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.ticket-users__table {
  display: flex;
  flex-direction: column;
  padding: 0 var(--tk-space-6);
}

.ticket-users__cols {
  display: grid;
  grid-template-columns: 44px 250px 280px minmax(0, 1fr) 180px;
  gap: var(--tk-space-2);
  align-items: center;
}

.ticket-users__thead {
  flex: none;
  height: 34px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-badge);
  letter-spacing: 0.6px;
  border-bottom: 1px solid var(--tk-color-border);
}

.ticket-users__op-head {
  text-align: right;
}

.ticket-users__rows {
  display: flex;
  flex-direction: column;
}

.ticket-users__row {
  height: 40px;
  flex: none;
  color: var(--tk-color-text);
  font-size: var(--tk-font-chip);
  line-height: 20px;
  border-bottom: 1px solid var(--tk-color-divider);

  &:last-child {
    border-bottom: 0;
  }
}

.ticket-users__idx {
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
}

.ticket-users__name {
  display: flex;
  gap: 8px;
  align-items: center;
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ticket-users__self {
  flex: none;
  height: 18px;
  padding: 0 6px;
  color: var(--tk-color-ink);
  font-size: 10px;
  font-weight: 600;
  line-height: 18px;
  background: var(--tk-color-acid);
  border-radius: var(--tk-radius-tag);
}

.ticket-users__type,
.ticket-users__no {
  overflow: hidden;
  color: var(--tk-color-ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ticket-users__no {
  font-family: var(--tk-font-num);
  font-variant-numeric: tabular-nums;
}

.ticket-users__op {
  display: flex;
  gap: 10px;
  align-items: center;
  justify-content: flex-end;
  white-space: nowrap;
}

.ticket-users__confirm {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  line-height: 18px;
}

.ticket-users__op-btn {
  padding: 0;
  color: var(--tk-color-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  font-weight: 500;
  line-height: 18px;
  background: none;
  border: 0;
  cursor: pointer;

  &:hover {
    color: var(--tk-color-primary-dark);
  }

  &.is-danger {
    color: var(--tk-color-danger);

    &:hover {
      color: var(--tk-color-danger-dark);
    }
  }
}

@media (max-width: 1100px) {
  .ticket-users__cols {
    grid-template-columns: 44px minmax(0, 1.2fr) minmax(0, 1fr) 160px;
  }

  .ticket-users__type,
  .ticket-users__thead span:nth-child(3) {
    display: none;
  }
}

@media (max-width: 900px) {
  .ticket-users__cols {
    grid-template-columns: 32px minmax(0, 1fr) 150px;
  }

  .ticket-users__type,
  .ticket-users__no,
  .ticket-users__thead span:nth-child(3),
  .ticket-users__thead span:nth-child(4) {
    display: none;
  }
}
</style>
