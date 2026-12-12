<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

import type { ProgramSummaryItem } from '@/api/types/program'
import { formatPrice, formatShowTime } from '@/utils/format'

interface Props {
  item: ProgramSummaryItem
  to?: string
  badge?: string
  showRemain?: boolean
  description?: string
}

const props = withDefaults(defineProps<Props>(), {
  showRemain: false,
})

// 外部深链优先，未指定时回落到节目详情路由
const link = computed(() => props.to ?? `/programs/${props.item.programId}`)
const location = computed(() => props.item.venue || props.item.city)
// 列表态余量仅作简要汇总，最终可售余量以详情页实时接口为准
const remain = computed(() =>
  props.item.categories.reduce((total, category) => total + category.remain, 0),
)
</script>

<template>
  <RouterLink class="program-card" :to="link">
    <img
      v-if="props.item.imageUrl"
      class="program-card__image"
      :src="props.item.imageUrl"
      :alt="props.item.title"
      loading="lazy"
    />
    <div v-else class="program-card__placeholder" aria-hidden="true"></div>

    <span v-if="props.badge" class="program-card__badge">{{ props.badge }}</span>

    <div class="program-card__scrim" aria-hidden="true"></div>

    <div class="program-card__body">
      <h3 class="program-card__title">{{ props.item.title }}</h3>
      <p v-if="props.description" class="program-card__description">{{ props.description }}</p>
      <p class="program-card__location">{{ location }}</p>
      <div class="program-card__footer">
        <span class="program-card__price">¥{{ formatPrice(props.item.minPrice) }} 起</span>
        <span class="program-card__time">{{ formatShowTime(props.item.showTime) }}</span>
      </div>
      <span v-if="props.showRemain" class="program-card__remain">余票 {{ remain }}</span>
    </div>
  </RouterLink>
</template>

<style scoped lang="scss">
.program-card {
  position: relative;
  display: block;
  aspect-ratio: 9 / 10;
  overflow: hidden;
  color: var(--tk-color-on-brand);
  text-decoration: none;
  background: var(--tk-gradient-brand);
  border-radius: var(--tk-radius-banner);

  &:hover {
    .program-card__image {
      transform: scale(1.04);
    }
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

.program-card__image {
  width: 100%;
  height: 100%;
  object-fit: cover;
  transition: transform 0.3s ease;
}

.program-card__placeholder {
  width: 100%;
  height: 100%;
  background: var(--tk-gradient-brand);
}

.program-card__badge {
  position: absolute;
  top: 14px;
  left: 14px;
  display: flex;
  align-items: center;
  height: 20px;
  padding: 0 var(--tk-space-3);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  color: var(--tk-color-accent);
  background: rgb(255 255 255 / 92%);
  border-radius: 10px;
}

.program-card__scrim {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  height: 42%;
  background: var(--tk-gradient-card);
  pointer-events: none;
}

.program-card__body {
  position: absolute;
  right: 14px;
  bottom: var(--tk-space-6);
  left: 14px;
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-1);
}

.program-card__title {
  margin: 0;
  overflow: hidden;
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.program-card__description {
  display: -webkit-box;
  margin: 0;
  overflow: hidden;
  font-size: var(--tk-font-xs);
  line-height: 1.4;
  color: var(--tk-color-on-brand-secondary);
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.program-card__location {
  margin: 0;
  overflow: hidden;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-on-card-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.program-card__footer {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--tk-space-2);
  margin-top: var(--tk-space-1);
}

.program-card__price {
  font-size: var(--tk-font-price);
  font-weight: 700;
  color: var(--tk-color-on-brand);
}

.program-card__time {
  font-size: var(--tk-font-xs);
  color: var(--tk-color-on-card-muted);
}

.program-card__remain {
  align-self: flex-start;
  padding: var(--tk-space-1) var(--tk-space-2);
  font-size: var(--tk-font-xs);
  background: rgb(255 255 255 / 18%);
  border-radius: var(--tk-radius-sm);
}

@media (max-width: 480px) {
  .program-card__body {
    right: var(--tk-space-4);
    left: var(--tk-space-4);
  }
}
</style>
