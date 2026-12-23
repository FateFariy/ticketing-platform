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
  flex: none;
  width: 200px;
  height: 48px;
  padding: 0;
  color: var(--tk-color-on-primary);
  font: inherit;
  font-size: var(--tk-font-action);
  font-weight: 600;
  letter-spacing: 0.5px;
  cursor: pointer;
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  transition: background-color 0.16s;

  &:hover:not(:disabled) {
    background: var(--tk-color-primary-dark);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }

  &:disabled {
    color: var(--tk-color-text-muted);
    cursor: not-allowed;
    background: var(--tk-color-pill-bg);
  }
}

@media (max-width: 640px) {
  .purchase-bar {
    width: 100%;
  }
}
</style>
