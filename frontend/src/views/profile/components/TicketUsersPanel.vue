<script setup lang="ts">
import { computed, ref } from 'vue'

import type { TicketUserItem } from '@/api/types/user'

import { idTypeLabel, maskIdNumber } from '../utils/profileFormat'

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

function onConfirm(ticketUserId: string): void {
  emit('delete', ticketUserId)
}

function onCancel(): void {
  emit('clearDeleteError')
}
</script>

<template>
  <section class="ticket-users" aria-labelledby="ticket-users-title">
    <div class="ticket-users__head">
      <h2 id="ticket-users-title" class="ticket-users__title">
        购票人<span class="ticket-users__count">共 {{ ticketUsers.length }} 位</span>
      </h2>
      <div class="ticket-users__actions">
        <button
          v-if="canExpand"
          type="button"
          class="ticket-users__toggle"
          :aria-expanded="expanded"
          @click="toggleExpanded"
        >
          {{ expanded ? '收起' : `展开全部 ${ticketUsers.length} 位` }}
        </button>
        <el-button class="ticket-users__add" type="primary" plain size="small" @click="emit('add')">
          + 新增购票人
        </el-button>
      </div>
    </div>

    <div v-if="failed" class="ticket-users__state">
      <span>加载失败，请稍后重试</span>
      <button type="button" class="ticket-users__retry" @click="emit('retry')">重试</button>
    </div>

    <div v-else-if="ticketUsers.length === 0" class="ticket-users__state">
      <span>还没有购票人</span>
      <span class="ticket-users__hint">添加后购票时可直接选择，无需重复填写证件信息</span>
      <el-button class="ticket-users__add" type="primary" plain size="small" @click="emit('add')">
        + 新增购票人
      </el-button>
    </div>

    <template v-else>
      <p v-if="deleteError" class="ticket-users__error">{{ deleteError }}</p>

      <div class="ticket-users__table">
        <div class="ticket-users__cols ticket-users__thead" role="row">
          <span>#</span>
          <span>姓名</span>
          <span>证件类型</span>
          <span>证件号码</span>
          <span class="ticket-users__op-head">操作</span>
        </div>

        <div
          v-for="(item, index) in visibleUsers"
          :key="item.id"
          class="ticket-users__cols ticket-users__row"
          role="row"
        >
          <span class="ticket-users__idx">{{ String(index + 1).padStart(2, '0') }}</span>
          <span class="ticket-users__name">
            {{ item.relName }}
            <el-tag v-if="isSelf(item.relName)" type="warning" size="small" effect="light">
              本人
            </el-tag>
          </span>
          <span class="ticket-users__type">{{ idTypeLabel(item.idType) }}</span>
          <span class="ticket-users__no">{{ maskIdNumber(item.idNumber) }}</span>
          <span class="ticket-users__op">
            <el-popconfirm
              title="确认删除该购票人？"
              confirm-button-type="danger"
              confirm-button-text="删除"
              cancel-button-text="取消"
              @confirm="onConfirm(item.id)"
              @cancel="onCancel"
            >
              <template #reference>
                <el-button link type="danger" size="small">删除</el-button>
              </template>
            </el-popconfirm>
          </span>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped lang="scss">
.ticket-users {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--tk-color-panel);
  border-radius: var(--tk-radius-md);
}

.ticket-users__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-3);
  padding: var(--tk-space-5) var(--tk-space-6) var(--tk-space-3);
}

.ticket-users__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.ticket-users__count {
  margin-left: var(--tk-space-2);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-weight: 400;
}

.ticket-users__actions {
  display: flex;
  flex: none;
  gap: var(--tk-space-3);
  align-items: center;
}

.ticket-users__toggle {
  padding: 0;
  color: var(--tk-color-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: none;
  border: none;
  cursor: pointer;

  &:hover {
    opacity: 0.72;
  }
}

.ticket-users__add.el-button--primary.is-plain,
.ticket-users__add.el-button--primary.is-plain:hover,
.ticket-users__add.el-button--primary.is-plain:focus {
  color: var(--tk-color-primary);
  background: var(--tk-color-selected-soft);
  border-color: transparent;
}

.ticket-users__add.el-button--primary.is-plain:hover {
  background: var(--tk-color-selected-soft-hover);
}

.ticket-users__state {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: center;
  padding: var(--tk-space-8) var(--tk-space-6);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

.ticket-users__hint {
  font-size: var(--tk-font-xs);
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

.ticket-users__error {
  margin: 0 var(--tk-space-6);
  padding: var(--tk-space-2) var(--tk-space-3);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}

.ticket-users__table {
  display: flex;
  flex-direction: column;
  padding: 0 var(--tk-space-6) var(--tk-space-3);
}

.ticket-users__cols {
  display: grid;
  grid-template-columns: 44px 220px 220px minmax(0, 1fr) 96px;
  gap: var(--tk-space-2);
  align-items: center;
}

.ticket-users__thead {
  height: 36px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  border-bottom: 1px solid var(--tk-color-divider);
}

.ticket-users__op-head {
  text-align: right;
}

.ticket-users__row {
  min-height: 44px;
  border-bottom: 1px solid var(--tk-color-divider);
  font-size: var(--tk-font-sm);

  &:last-child {
    border-bottom: 0;
  }
}

.ticket-users__idx {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
}

.ticket-users__name {
  display: flex;
  gap: var(--tk-space-2);
  align-items: center;
  overflow: hidden;
  color: var(--tk-color-text);
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ticket-users__type,
.ticket-users__no {
  overflow: hidden;
  color: var(--tk-color-text-secondary);
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ticket-users__op {
  display: flex;
  justify-content: flex-end;
}

@media (max-width: 900px) {
  .ticket-users__cols {
    grid-template-columns: 32px minmax(0, 1fr) 96px;
  }

  .ticket-users__type,
  .ticket-users__no {
    display: none;
  }
}
</style>
