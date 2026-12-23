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
  <section class="sale-calendar" aria-label="本周开售">
    <div class="sale-calendar__head">
      <h2 class="sale-calendar__title">开售日历</h2>
      <span class="sale-calendar__sub">按开售日排列</span>
    </div>

    <ul v-if="props.items.length > 0" class="sale-calendar__list">
      <li v-for="item in props.items" :key="item.programId">
        <button class="sale-calendar__row" type="button" @click="emit('select', item.programId)">
          <span class="sale-calendar__date">
            <b>{{ formatSaleStartTime(item.saleStartTime).split(' ')[0] }}</b>
            <small>{{ formatSaleStartTime(item.saleStartTime).split(' ')[1] }}</small>
          </span>
          <span class="sale-calendar__detail">
            <b>{{ item.title }}</b>
            <span>{{ item.venue }} · ¥{{ formatPriceInteger(item.minPrice) }} 起</span>
          </span>
        </button>
      </li>
    </ul>
    <p v-else class="sale-calendar__empty">近期无开售演出</p>
  </section>
</template>

<style scoped lang="scss">
.sale-calendar__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--tk-color-ink);
}

.sale-calendar__title {
  margin: 0;
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-panel-title);
  font-weight: 900;
  letter-spacing: 1px;
}

.sale-calendar__sub {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-badge);
}

.sale-calendar__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.sale-calendar__row {
  display: grid;
  grid-template-columns: 74px minmax(0, 1fr);
  gap: var(--tk-space-3);
  align-items: baseline;
  width: 100%;
  padding: 14px 0;
  color: inherit;
  font: inherit;
  text-align: left;
  background: none;
  border: 0;
  border-bottom: 1px solid var(--tk-color-border);
  cursor: pointer;
  transition: padding-left 0.16s;

  &:hover {
    padding-left: 6px;
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

.sale-calendar__date {
  b {
    display: block;
    font-family: var(--tk-font-num);
    font-size: var(--tk-font-sale);
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  small {
    display: block;
    margin-top: 3px;
    color: var(--tk-color-text-muted);
    font-size: 10px;
  }
}

.sale-calendar__detail {
  min-width: 0;

  b {
    display: block;
    overflow: hidden;
    font-size: var(--tk-font-chip);
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  span {
    display: block;
    margin-top: 3px;
    overflow: hidden;
    color: var(--tk-color-text-muted);
    font-size: var(--tk-font-badge);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.sale-calendar__empty {
  margin: var(--tk-space-6) 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
  text-align: center;
}
</style>
