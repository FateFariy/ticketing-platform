<script setup lang="ts">
interface StatusTab {
  label: string
  value: number
}

interface Props {
  status: number
}

const props = defineProps<Props>()

const emit = defineEmits<{ change: [status: number] }>()

/** 状态页签与请求状态的映射，默认「全部」 */
const TABS: StatusTab[] = [
  { label: '全部', value: -1 },
  { label: '待支付', value: 0 },
  { label: '已支付', value: 1 },
  { label: '已取消', value: 2 },
  { label: '已退款', value: 3 },
]
</script>

<template>
  <nav class="order-status-tabs" aria-label="订单状态">
    <button
      v-for="tab in TABS"
      :key="tab.value"
      type="button"
      class="order-status-tabs__tab"
      :class="{ 'is-active': props.status === tab.value }"
      :aria-current="props.status === tab.value ? 'true' : undefined"
      @click="emit('change', tab.value)"
    >
      <span>{{ tab.label }}</span>
    </button>
  </nav>
</template>

<style scoped lang="scss">
.order-status-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-1);
  margin-top: var(--tk-space-4);
}

.order-status-tabs__tab {
  display: inline-flex;
  align-items: center;
  height: 30px;
  padding: 0 var(--tk-space-3);
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  white-space: nowrap;
  transition:
    color 0.14s,
    background 0.14s;

  &:hover {
    color: var(--tk-color-text);
    background: var(--tk-color-hover-veil);
  }

  &.is-active {
    color: var(--tk-color-paper);
    font-weight: 500;
    background: var(--tk-color-ink);

    &:hover {
      color: var(--tk-color-paper);
      background: var(--tk-color-ink);
    }
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}
</style>
