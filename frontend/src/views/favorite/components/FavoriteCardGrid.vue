<script setup lang="ts">
import { ref } from 'vue'

import type { WishlistItem } from '@/api/types/user'
import ProgramCard from '@/components/program/ProgramCard.vue'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { formatShowTime } from '@/utils/format'

interface Props {
  items: WishlistItem[]
}

const props = defineProps<Props>()

/** 收藏网格容器，用于首屏错峰入场 */
const gridRef = ref<HTMLElement | null>(null)
useStaggerReveal(gridRef, () => props.items.length)

const emit = defineEmits<{ (e: 'remove', programId: string): void }>()

/** 失效条目的节目状态值 */
const SHELF_STATUS_INVALID = 3

/** 失效条目没有摘要，标题以兜底文案呈现 */
const INVALID_TITLE = '节目已失效'

function isInvalid(item: WishlistItem): boolean {
  return item.shelfStatus === SHELF_STATUS_INVALID
}

/** 剧种角标取首个类型，空数组时不渲染 */
function badgeOf(item: WishlistItem): string | undefined {
  return item.genres[0]
}

/** 场馆与时间合并为地点行，时间缺失时只显示场馆 */
function locationOf(item: WishlistItem): string {
  const venue = item.venue || item.city
  const time = formatShowTime(item.showTime)
  return time ? `${venue} · ${time}` : venue
}
</script>

<template>
  <div ref="gridRef" class="favorite-grid">
    <ProgramCard
      v-for="item in props.items"
      :key="item.programId"
      :item="{
        programId: item.programId,
        title: isInvalid(item) ? INVALID_TITLE : item.title,
        imageUrl: item.imageUrl,
        city: item.city,
        venue: item.venue,
        showTime: item.showTime,
        minPrice: item.minPrice,
      }"
      :badge="isInvalid(item) ? undefined : badgeOf(item)"
      :location-text="isInvalid(item) ? INVALID_TITLE : locationOf(item)"
      :navigable="!isInvalid(item)"
      :show-price="!isInvalid(item)"
    >
      <template #actions>
        <button
          type="button"
          class="favorite-grid__remove"
          @click="emit('remove', item.programId)"
        >
          取消收藏
        </button>
      </template>
    </ProgramCard>
  </div>
</template>

<style scoped lang="scss">
.favorite-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--tk-space-6);
}

.favorite-grid__remove {
  padding: var(--tk-space-1) var(--tk-space-2);
  color: var(--tk-color-primary-light);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: none;
  border: none;
  cursor: pointer;

  &:hover {
    color: var(--tk-color-on-brand);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

@media (max-width: 1024px) {
  .favorite-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 768px) {
  .favorite-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
