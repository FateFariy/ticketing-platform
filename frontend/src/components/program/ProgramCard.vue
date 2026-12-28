<script lang="ts" setup>
import {computed, onBeforeUnmount, onMounted, ref} from 'vue'
import {RouterLink} from 'vue-router'

import type {ProgramCategoryItem} from '@/api/types/program'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import {formatPriceInteger, formatShowTime} from '@/utils/format'

/** 卡片距视口下沿 1200px 内即提前解除懒加载，避免滚动到卡片时才开始拉取图片 */
const PRELOAD_ROOT_MARGIN = '0px 0px 1200px 0px'
const preloadCallbacks = new WeakMap<Element, () => void>()
let preloadObserver: IntersectionObserver | undefined

/** 所有节目卡共享一个预加载观察器 */
function getPreloadObserver(): IntersectionObserver {
  if (!preloadObserver) {
    preloadObserver = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (!entry.isIntersecting) continue
          preloadCallbacks.get(entry.target)?.()
          preloadCallbacks.delete(entry.target)
          preloadObserver?.unobserve(entry.target)
        }
      },
      {rootMargin: PRELOAD_ROOT_MARGIN},
    )
  }
  return preloadObserver
}

/** 卡片实际使用的节目字段，允许收藏条目等精简结构直接复用 */
interface ProgramCardItem {
  programId: string
  title: string
  imageUrl: string
  city: string
  venue: string
  showTime: string
  minPrice: string
  genres?: string[]
  categories?: ProgramCategoryItem[]
}

interface Props {
  item: ProgramCardItem
  to?: string
  badge?: string
  showRemain?: boolean
  description?: string
  /** 覆盖地点行文案，收藏页用于「场馆 · 时间」合并展示 */
  locationText?: string
  /** 是否整卡可导航；失效收藏条目关闭 */
  navigable?: boolean
  /** 是否展示起价；失效收藏条目关闭 */
  showPrice?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  showRemain: false,
  navigable: true,
  showPrice: true,
})

// 占位态仅用于收敛海报底色，避免白底卡片中出现深色块
const imageFallback = ref(true)
const cardRef = ref<HTMLElement | null>(null)
const imageLoading = ref<'lazy' | 'eager'>('lazy')

onMounted(() => {
  const element = cardRef.value
  if (!element) return
  preloadCallbacks.set(element, () => {
    imageLoading.value = 'eager'
  })
  getPreloadObserver().observe(element)
})

onBeforeUnmount(() => {
  const element = cardRef.value
  if (!element) return
  preloadCallbacks.delete(element)
  getPreloadObserver().unobserve(element)
})

// 外部深链优先，未指定时回落到节目详情路由
const link = computed(() => props.to ?? `/programs/${props.item.programId}`)
const location = computed(() => props.locationText ?? (props.item.venue || props.item.city))
const showTimeText = computed(() => formatShowTime(props.item.showTime).replace('-', '/'))
// 类型角标取首个非空类型，空数组时不渲染
const genreText = computed(() => props.item.genres?.find((genre) => genre.trim() !== ''))
// 列表态余量仅作简要汇总，最终可售余量以详情页实时接口为准
const remain = computed(() =>
  (props.item.categories ?? []).reduce((total, category) => total + category.remain, 0),
)
</script>

<template>
  <div ref="cardRef" :class="{ 'program-card--fallback': imageFallback }" class="program-card">
    <component
      :is="props.navigable ? RouterLink : 'div'"
      class="program-card__link"
      v-bind="props.navigable ? { to: link, 'aria-label': props.item.title } : {}"
    >
      <div class="program-card__media">
        <ImageWithFallback
          :alt="props.item.title"
          :loading="imageLoading"
          :src="props.item.imageUrl"
          class="program-card__poster"
          @fallback-change="imageFallback = $event"
        />
        <span v-if="genreText" class="program-card__genre">{{ genreText }}</span>
        <span v-if="props.badge" class="program-card__badge">{{ props.badge }}</span>
      </div>

      <div class="program-card__body">
        <span class="program-card__title">{{ props.item.title }}</span>
        <span v-if="props.description" class="program-card__description">{{
            props.description
          }}</span>
        <span class="program-card__location">{{ location }}</span>
        <span v-if="props.showRemain" class="program-card__remain">余票 {{ remain }}</span>
        <span class="program-card__footer">
          <span v-if="props.showPrice" class="program-card__price"
          >¥{{ formatPriceInteger(props.item.minPrice) }}<em>起</em></span
          >
          <span v-if="showTimeText" class="program-card__time">{{ showTimeText }}</span>
        </span>
      </div>
    </component>
    <div class="program-card__actions">
      <slot name="actions"/>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.program-card {
  position: relative;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: 2px;
  transition: transform 0.22s ease,
  border-color 0.22s ease,
  box-shadow 0.22s ease;

  &:hover {
    border-color: var(--tk-color-ink);
    box-shadow: 0 16px 34px rgb(18 19 22 / 10%);
    transform: translateY(-4px);

    .program-card__poster :deep(img) {
      transform: scale(1.03);
    }

    .program-card__title {
      color: var(--tk-color-primary);
    }
  }

  &:active {
    transform: translateY(-1px);
  }
}

.program-card__link {
  display: flex;
  flex: 1;
  flex-direction: column;
  color: inherit;
  text-decoration: none;

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
  }
}

.program-card__actions {
  position: absolute;
  right: var(--tk-space-3);
  bottom: var(--tk-space-3);
  z-index: 1;
}

.program-card__media {
  position: relative;
  display: block;
  aspect-ratio: 3 / 4;
  overflow: hidden;
  background: var(--tk-color-divider);
}

.program-card__poster {
  width: 100%;
  height: 100%;

  :deep(img) {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center;
    transition: transform 0.45s cubic-bezier(0.16, 1, 0.3, 1);
  }
}

.program-card__genre {
  position: absolute;
  top: 10px;
  left: 10px;
  display: block;
  max-width: calc(50% - 16px);
  height: 22px;
  padding: 0 var(--tk-space-2);
  overflow: hidden;
  color: var(--tk-color-ink);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 22px;
  text-overflow: ellipsis;
  white-space: nowrap;
  background: var(--tk-color-on-night-badge);
  border-radius: var(--tk-radius-tag);
}

.program-card__badge {
  position: absolute;
  top: 10px;
  right: 10px;
  display: block;
  max-width: calc(50% - 16px);
  height: 22px;
  padding: 0 var(--tk-space-2);
  overflow: hidden;
  color: var(--tk-color-ink);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 22px;
  text-overflow: ellipsis;
  white-space: nowrap;
  background: var(--tk-color-acid);
  border-radius: 2px;
}

.program-card__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  padding: 14px var(--tk-space-4);
}

.program-card__title {
  overflow: hidden;
  color: var(--tk-color-text);
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  line-height: 22px;
  text-overflow: ellipsis;
  white-space: nowrap;
  transition: color 0.16s;
}

.program-card__description {
  display: -webkit-box;
  margin-top: var(--tk-space-1);
  overflow: hidden;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  line-height: 1.4;
  -webkit-box-orient: vertical;
  box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
}

.program-card__location {
  margin-top: 5px;
  overflow: hidden;
  color: var(--tk-color-ink-3);
  font-size: var(--tk-font-xs);
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.program-card__remain {
  align-self: flex-start;
  margin-top: var(--tk-space-2);
  padding: 2px var(--tk-space-2);
  color: var(--tk-color-limit-text);
  font-size: var(--tk-font-badge);
  background: var(--tk-color-limit-bg);
  border-radius: 2px;
}

.program-card__footer {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--tk-space-2);
  margin-top: var(--tk-space-3);
  padding-top: 10px;
  border-top: 1px solid var(--tk-color-divider);
}

.program-card__price {
  color: var(--tk-color-ink);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-price);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1;

  em {
    margin-left: 2px;
    color: var(--tk-color-ink-3);
    font-family: var(--tk-font-sans);
    font-size: 11px;
    font-style: normal;
    font-weight: 400;
  }
}

.program-card__time {
  color: var(--tk-color-ink-3);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

@media (prefers-reduced-motion: reduce) {
  .program-card,
  .program-card__poster :deep(img),
  .program-card__title {
    transition: none;
  }
}

@media (max-width: 480px) {
  .program-card__body {
    padding: var(--tk-space-3);
  }
}
</style>
