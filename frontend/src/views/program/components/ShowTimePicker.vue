<script setup lang="ts">
import type { ShowTimeItem } from '@/api/types/program'
import { formatShowTime } from '@/utils/format'

interface Props {
  items: ShowTimeItem[]
  selectedId: string
}

const props = defineProps<Props>()

const emit = defineEmits<{ select: [showTimeId: string] }>()
</script>

<template>
  <!-- 空数组时由父级渲染空态，本组件不占位 -->
  <div v-if="props.items.length > 0" class="show-time-picker">
    <button
      v-for="item in props.items"
      :key="item.showTimeId"
      type="button"
      class="show-time-picker__item"
      :class="{ 'is-selected': item.showTimeId === props.selectedId }"
      :aria-pressed="item.showTimeId === props.selectedId ? 'true' : 'false'"
      @click="emit('select', item.showTimeId)"
    >
      {{ formatShowTime(item.showTime) }}
    </button>
  </div>
</template>

<style scoped lang="scss">
.show-time-picker {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-2);
}

.show-time-picker__item {
  display: inline-flex;
  min-width: 120px;
  height: 44px;
  align-items: center;
  justify-content: center;
  padding: var(--tk-space-2) var(--tk-space-3);
  color: var(--tk-color-text-secondary);
  font: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover {
    border-color: var(--tk-color-primary);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }

  &.is-selected {
    color: var(--tk-color-accent);
    background: var(--tk-color-selected-soft);
    border-color: var(--tk-color-primary);
  }
}
</style>
