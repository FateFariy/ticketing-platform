<script setup lang="ts">
import type { ProgramSummaryItem } from '@/api/types/program'
import { formatPriceInteger, formatSaleStartTime } from '@/utils/format'

interface Props {
  items: ProgramSummaryItem[]
}

const props = defineProps<Props>()

// 仅上报节目标识，详情跳转由父组件统一处理
const emit = defineEmits<{ (e: 'select', programId: string): void }>()
</script>

<template>
  <section class="home-aside-panel">
    <h2 class="home-aside-panel__title">本周开售</h2>

    <ul v-if="props.items.length > 0" class="home-aside-panel__list">
      <li v-for="item in props.items" :key="item.programId" class="home-aside-panel__item">
        <button
          class="home-aside-panel__entry"
          type="button"
          @click="emit('select', item.programId)"
        >
          <span class="home-aside-panel__date">
            <span class="home-aside-panel__date-day">{{
              formatSaleStartTime(item.saleStartTime).split(' ')[0]
            }}</span>
            <span class="home-aside-panel__date-week">{{
              formatSaleStartTime(item.saleStartTime).split(' ')[1]
            }}</span>
          </span>
          <span class="home-aside-panel__detail">
            <span class="home-aside-panel__name">{{ item.title }}</span>
            <span class="home-aside-panel__meta">
              <span class="home-aside-panel__venue">{{ item.venue }}</span>
              <span class="home-aside-panel__price"> · ¥{{ formatPriceInteger(item.minPrice) }} 起</span>
            </span>
          </span>
        </button>
      </li>
    </ul>
    <p v-else class="home-aside-panel__empty">近期无开售演出</p>
  </section>
</template>

<style scoped lang="scss">
.home-aside-panel {
  min-height: 336px;
  padding: var(--tk-space-5);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-banner);
}

.home-aside-panel__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-panel-title);
  font-weight: 700;
}

.home-aside-panel__list {
  margin: var(--tk-space-4) 0 0;
  padding: 0;
  list-style: none;
}

.home-aside-panel__item + .home-aside-panel__item {
  margin-top: var(--tk-space-3);
  padding-top: var(--tk-space-3);
  border-top: 1px solid var(--tk-color-divider);
}

.home-aside-panel__entry {
  display: flex;
  width: 100%;
  align-items: flex-start;
  gap: var(--tk-space-4);
  padding: 0;
  color: inherit;
  font: inherit;
  text-align: left;
  background: transparent;
  border: 0;
  cursor: pointer;

  &:hover {
    .home-aside-panel__name {
      color: var(--tk-color-primary);
    }
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}

.home-aside-panel__date {
  display: flex;
  flex: 0 0 auto;
  flex-direction: column;
  gap: var(--tk-space-1);
  min-width: 54px;
}

.home-aside-panel__date-day {
  color: var(--tk-color-accent);
  font-size: var(--tk-font-sale);
  font-weight: 700;
}

.home-aside-panel__date-week {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-week);
}

.home-aside-panel__detail {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-1);
  min-width: 0;
}

.home-aside-panel__name {
  overflow: hidden;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.home-aside-panel__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.home-aside-panel__venue {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.home-aside-panel__price {
  color: var(--tk-color-text-muted);
}

.home-aside-panel__empty {
  margin: var(--tk-space-6) 0 var(--tk-space-2);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
  text-align: center;
}
</style>
