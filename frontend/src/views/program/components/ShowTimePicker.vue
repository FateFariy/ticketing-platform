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
  gap: 10px;
  margin-top: 12px;
}

.show-time-picker__item {
  width: 148px;
  height: 46px;
  padding: 0;
  color: var(--tk-color-ink-2);
  font: inherit;
  font-size: var(--tk-font-chip);
  font-weight: 500;
  cursor: pointer;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  transition:
    border-color 0.16s,
    background-color 0.16s,
    color 0.16s;

  &:hover {
    color: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }

  &.is-selected {
    color: var(--tk-color-paper);
    background: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
  }
}
</style>
