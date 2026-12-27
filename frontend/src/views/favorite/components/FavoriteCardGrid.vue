<script lang="ts" setup>
import {ref} from 'vue'
import {RouterLink} from 'vue-router'

import type {FavoriteItem} from '@/api/types/user'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import FavoriteButton from '@/components/program/FavoriteButton.vue'
import {useStaggerReveal} from '@/composables/useStaggerReveal'
import {formatPriceInteger, formatShowDateTime} from '@/utils/format'

interface Props {
  items: FavoriteItem[]
}

const props = defineProps<Props>()

/** 收藏网格容器，用于首屏错峰入场 */
const gridRef = ref<HTMLElement | null>(null)
useStaggerReveal(gridRef, () => props.items.length)

const emit = defineEmits<{
  optimistic: [favorited: boolean, programId: string]
  change: [favorited: boolean, programId: string]
}>()

function handleOptimistic(favorited: boolean, programId: string): void {
  emit('optimistic', favorited, programId)
}

function handleChange(favorited: boolean, programId: string): void {
  emit('change', favorited, programId)
}

/** 失效条目的节目状态值 */
const SHELF_STATUS_INVALID = 3

/** 失效条目没有摘要，标题以兜底文案呈现 */
const INVALID_TITLE = '节目已失效'

function isInvalid(item: FavoriteItem): boolean {
  return item.shelfStatus === SHELF_STATUS_INVALID
}

/** 失效条目统一以兜底标题展示 */
function titleOf(item: FavoriteItem): string {
  return isInvalid(item) ? INVALID_TITLE : item.title
}

/** 剧种角标取首个类型，失效或空数组时不渲染 */
function badgeOf(item: FavoriteItem): string | undefined {
  return isInvalid(item) ? undefined : item.genres[0]
}

/** 卡片副标题按「场馆 · MM-DD HH:mm」展示，失效条目回退兜底文案 */
function metaOf(item: FavoriteItem): string {
  if (isInvalid(item)) return INVALID_TITLE
  return [item.venue || item.city, formatShowDateTime(item.showTime)].filter(Boolean).join(' · ')
}
</script>

<template>
  <div ref="gridRef" class="favorite-grid">
    <article
      v-for="item in props.items"
      :key="item.programId"
      :class="{ 'is-invalid': isInvalid(item) }"
      class="favorite-card"
    >
      <component
        :is="isInvalid(item) ? 'div' : RouterLink"
        :aria-label="titleOf(item)"
        :to="isInvalid(item) ? undefined : `/programs/${item.programId}`"
        class="favorite-card__link"
      >
        <ImageWithFallback
          :alt="titleOf(item)"
          :src="item.imageUrl"
          class="favorite-card__poster"
        />
        <span v-if="badgeOf(item)" class="favorite-card__genre">{{ badgeOf(item) }}</span>
        <span class="favorite-card__body">
          <span class="favorite-card__name">{{ titleOf(item) }}</span>
          <span class="favorite-card__meta">{{ metaOf(item) }}</span>
          <span v-if="!isInvalid(item)" class="favorite-card__foot">
            <span class="favorite-card__price"
            >¥{{ formatPriceInteger(item.minPrice) }}<em>起</em></span
            >
          </span>
        </span>
      </component>
      <FavoriteButton
        :initial-favorite="true"
        :program-id="item.programId"
        class="favorite-card__favorite"
        variant="text"
        @change="handleChange"
        @optimistic="handleOptimistic"
      />
    </article>
  </div>
</template>

<style lang="scss" scoped>
.favorite-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--tk-space-6);
  margin-top: 22px;
}

.favorite-card {
  position: relative;
  overflow: hidden;
  background: var(--tk-color-night);
  border-radius: var(--tk-radius-tag);
  transition: transform 0.2s ease,
  box-shadow 0.2s ease;

  &::after {
    position: absolute;
    right: 0;
    bottom: 0;
    left: 0;
    height: 140px;
    pointer-events: none;
    content: '';
    background: var(--tk-gradient-poster);
  }

  &:hover {
    box-shadow: 0 18px 38px rgb(18 19 22 / 18%);
    transform: translateY(-4px);
  }
}

.favorite-card__link {
  position: relative;
  display: block;
  aspect-ratio: 3 / 4;
  color: inherit;
  text-decoration: none;

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
  }
}

.favorite-card__poster {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  color: var(--tk-color-on-night-muted);

  :deep(img) {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
}

.favorite-card__genre {
  position: absolute;
  top: 14px;
  left: 14px;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 10px;
  color: var(--tk-color-ink);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  letter-spacing: 0.5px;
  background: var(--tk-color-on-night-badge);
  border-radius: var(--tk-radius-tag);
}

.favorite-card__body {
  position: absolute;
  right: 14px;
  bottom: 14px;
  left: 14px;
  z-index: 1;
  display: flex;
  flex-direction: column;
  color: var(--tk-color-on-night);
}

.favorite-card__name {
  overflow: hidden;
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  line-height: 22px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.favorite-card__meta {
  margin-top: 4px;
  overflow: hidden;
  color: var(--tk-color-on-night-meta);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.favorite-card__foot {
  display: flex;
  gap: 8px;
  align-items: baseline;
  min-height: 22px;
  margin-top: 12px;
  padding-right: 76px;
}

.favorite-card__price {
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-price-lg);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1;

  em {
    margin-left: 2px;
    color: var(--tk-color-on-night-muted);
    font-family: var(--tk-font-sans);
    font-size: var(--tk-font-badge);
    font-style: normal;
    font-weight: 400;
  }
}

.favorite-card__favorite {
  position: absolute;
  right: calc(var(--tk-space-4) - var(--tk-space-1));
  bottom: calc(var(--tk-space-4) - var(--tk-space-1));
  z-index: 2;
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
