<script setup lang="ts">
interface Props {
  disabled: boolean
}

defineProps<Props>()

// 仅上报购买意图，下单流程由父组件负责，组件内不调用订单 API
const emit = defineEmits<{ purchase: [] }>()
</script>

<template>
  <button type="button" class="purchase-bar" :disabled="disabled" @click="emit('purchase')">
    立即购买
  </button>
</template>

<style scoped lang="scss">
.purchase-bar {
  flex: 0 1 280px;
  min-height: 52px;
  padding: var(--tk-space-3) var(--tk-space-5);
  color: var(--tk-color-on-primary);
  font: inherit;
  font-size: var(--tk-font-price);
  background: var(--tk-color-primary);
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover:not(:disabled) {
    background: var(--tk-color-accent);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }

  &:disabled {
    color: var(--tk-color-text-muted);
    background: var(--tk-color-pill-bg);
    cursor: not-allowed;
  }
}

@media (max-width: 640px) {
  .purchase-bar {
    flex: 1 1 100%;
  }
}
</style>
