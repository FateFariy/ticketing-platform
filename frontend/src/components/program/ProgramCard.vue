<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'

import type { ProgramCategoryItem } from '@/api/types/program'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import { formatPriceInteger, formatShowTime } from '@/utils/format'

/** 卡片实际使用的节目字段，允许收藏条目等精简结构直接复用 */
interface ProgramCardItem {
  programId: string
  title: string
  imageUrl: string
  city: string
  venue: string
  showTime: string
  minPrice: string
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

// 图片占位时卡片切浅色底，避免露出品牌渐变冒充图片
const imageFallback = ref(true)

// 外部深链优先，未指定时回落到节目详情路由
const link = computed(() => props.to ?? `/programs/${props.item.programId}`)
const location = computed(() => props.locationText ?? (props.item.venue || props.item.city))
const showTimeText = computed(() =>
  props.locationText ? '' : formatShowTime(props.item.showTime),
)
// 列表态余量仅作简要汇总，最终可售余量以详情页实时接口为准
const remain = computed(() =>
  (props.item.categories ?? []).reduce((total, category) => total + category.remain, 0),
)
</script>

<template>
  <div class="program-card" :class="{ 'program-card--fallback': imageFallback }">
    <component
      :is="props.navigable ? RouterLink : 'div'"
      class="program-card__link"
      v-bind="props.navigable ? { to: link, 'aria-label': props.item.title } : {}"
    >
      <ImageWithFallback
        class="program-card__image"
        :src="props.item.imageUrl"
        :alt="props.item.title"
        @fallback-change="imageFallback = $event"
      />

      <span v-if="props.badge" class="program-card__badge">{{ props.badge }}</span>

      <div class="program-card__scrim" aria-hidden="true"></div>

      <div class="program-card__body">
        <h3 class="program-card__title">{{ props.item.title }}</h3>
        <p v-if="props.description" class="program-card__description">{{ props.description }}</p>
        <p class="program-card__location">{{ location }}</p>
        <div class="program-card__footer">
          <span v-if="props.showPrice" class="program-card__price"
            >¥{{ formatPriceInteger(props.item.minPrice) }} 起</span
          >
          <span v-if="showTimeText" class="program-card__time">{{ showTimeText }}</span>
        </div>
        <span v-if="props.showRemain" class="program-card__remain">余票 {{ remain }}</span>
      </div>
    </component>
    <div class="program-card__actions">
      <slot name="actions" />
    </div>
  </div>
</template>

<style scoped lang="scss">
.program-card {
  position: relative;
  display: block;
  aspect-ratio: 9 / 10;
  overflow: hidden;
  color: var(--tk-color-on-brand);
  background: var(--tk-gradient-brand);
  border-radius: var(--tk-radius-banner);

  &:hover {
    .program-card__image {
      transform: scale(1.04);
    }
  }

  &--fallback {
    color: var(--tk-color-text);
    background: var(--tk-color-surface);

    // 占位提示上移，避开卡片底部叠加的标题信息
    .program-card__image :deep(.image-with-fallback__fallback) {
      padding-bottom: 34%;
    }

    .program-card__scrim {
      display: none;
    }

    .program-card__badge {
      color: var(--tk-color-accent);
      background: var(--tk-color-pill-bg);
    }

    .program-card__title,
    .program-card__price {
      color: var(--tk-color-text);
    }

    .program-card__location,
    .program-card__time,
    .program-card__description {
      color: var(--tk-color-text-secondary);
    }
  }
}

.program-card__link {
  position: absolute;
  inset: 0;
  color: inherit;
  text-decoration: none;

  // stretched-link：整卡可点击，但不包裹 actions 插槽中的交互元素
  &::after {
    position: absolute;
    inset: 0;
    content: '';
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: -2px;
  }
}

.program-card__actions {
  position: absolute;
  right: var(--tk-space-4);
  bottom: var(--tk-space-4);
  z-index: 1;
}

.program-card__image {
  transition: transform 0.3s ease;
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
