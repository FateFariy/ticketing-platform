<script lang="ts" setup>
import {computed} from 'vue'
import {RouterLink} from 'vue-router'

import type {RunProgramCard} from '@/api/types/assistant'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import FavoriteButton from '@/components/program/FavoriteButton.vue'
import {formatPrice, formatShowTime} from '@/utils/format'

/** 助手消息流内嵌的横向节目卡属性 */
interface Props {
  card: RunProgramCard
}

const props = defineProps<Props>()

// 只拼 programId，避免把本轮检索条件带进主站详情页地址
const link = computed(() => `/programs/${props.card.programId}`)
const soldOut = computed(() => props.card.hasRemain === false)
const locationText = computed(() => props.card.venue || props.card.city)
const showTimeText = computed(() => formatShowTime(props.card.showTime))
const genreText = computed(() => props.card.genres?.find((genre) => genre.trim() !== '') ?? '')
const minPriceText = computed(() => formatPrice(props.card.minPrice))
// 仅当最高价合法且与最低价不同才展示区间，其余情况只展示起价
const maxPriceText = computed(() => {
  const max = formatPrice(props.card.maxPrice)
  if (!max || !minPriceText.value) return ''
  if (max === minPriceText.value) return ''
  return max
})
const priceText = computed(() => {
  if (!minPriceText.value) return ''
  return maxPriceText.value
    ? `¥${minPriceText.value} - ¥${maxPriceText.value}`
    : `¥${minPriceText.value}起`
})
const ariaLabel = computed(() => {
  const parts = [`查看节目 ${props.card.title}`]
  if (genreText.value) parts.push(genreText.value)
  if (locationText.value) parts.push(locationText.value)
  if (showTimeText.value) parts.push(showTimeText.value)
  if (priceText.value) parts.push(priceText.value)
  if (soldOut.value) parts.push('已售罄')
  return parts.join('，')
})
</script>

<template>
  <article :class="{ 'program-card-item--sold-out': soldOut }" class="program-card-item">
    <RouterLink
      :aria-label="ariaLabel"
      :data-program-id="card.programId"
      :to="link"
      class="program-card-item__link"
    />

    <div class="program-card-item__media">
      <ImageWithFallback
        :alt="card.title"
        :src="card.imageUrl"
        class="program-card-item__poster"
        fallback-icon-size="var(--tk-font-sm)"
        fit="cover"
      />
      <span v-if="genreText" class="program-card-item__genre">{{ genreText }}</span>
      <span v-if="soldOut" class="program-card-item__soldout">售罄</span>
    </div>

    <div class="program-card-item__body">
      <span class="program-card-item__title">{{ card.title }}</span>
      <div class="program-card-item__meta">
        <span v-if="locationText" class="program-card-item__venue">{{ locationText }}</span>
        <span v-if="showTimeText" class="program-card-item__time">{{ showTimeText }}</span>
      </div>

      <div class="program-card-item__footer">
        <span
          v-if="priceText"
          :class="{
            'program-card-item__price--range': maxPriceText,
            'program-card-item__price--muted': soldOut,
          }"
          class="program-card-item__price"
        >
          <span v-if="maxPriceText">¥{{ minPriceText }} - ¥{{ maxPriceText }}</span>
          <span v-else>¥{{ minPriceText }}<em>起</em></span>
        </span>

        <FavoriteButton
          :label="card.title"
          :program-id="card.programId"
          class="program-card-item__favorite"
          variant="icon"
        />
      </div>
    </div>
  </article>
</template>

<style lang="scss" scoped>
.program-card-item {
  position: relative;
  display: flex;
  width: min(100%, calc(var(--tk-assistant-card-width) - 80px));
  overflow: hidden;
  color: var(--tk-assistant-ink);
  background: var(--tk-assistant-raised);
  border: 1px solid var(--tk-assistant-hairline);
  border-radius: var(--tk-radius-card);
  transition: border-color var(--tk-assistant-motion-fast) ease,
  box-shadow var(--tk-assistant-motion-fast) ease,
  transform var(--tk-assistant-motion-fast) ease;

  &:hover {
    border-color: var(--tk-assistant-hairline-strong);
    box-shadow: var(--tk-assistant-shadow-float);
    transform: translateY(-1px);

    .program-card-item__title {
      color: var(--tk-assistant-accent);
    }

    .program-card-item__poster :deep(img) {
      transform: scale(1.04);
    }
  }
}

.program-card-item__link {
  position: absolute;
  inset: 0;
  z-index: 1;

  &:focus-visible {
    outline: 2px solid var(--tk-assistant-accent);
    outline-offset: -2px;
  }
}

.program-card-item__media {
  position: relative;
  flex: none;
  width: var(--tk-assistant-card-poster-width);
  aspect-ratio: 3 / 4;
  overflow: hidden;
  background: var(--tk-assistant-surface-card);
}

.program-card-item__poster {
  width: 100%;
  height: 100%;

  :deep(img) {
    display: block;
    width: 100%;
    height: 100%;
    transition: transform 0.36s var(--tk-assistant-ease-out);
  }
}

.program-card-item__genre {
  position: absolute;
  top: var(--tk-space-2);
  left: var(--tk-space-2);
  display: block;
  max-width: 64%;
  padding: 0 5px;
  overflow: hidden;
  color: var(--tk-color-ink);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 1.7;
  text-overflow: ellipsis;
  white-space: nowrap;
  background: var(--tk-color-on-night-badge);
  border-radius: var(--tk-radius-tag);
}

.program-card-item__soldout {
  position: absolute;
  bottom: var(--tk-space-2);
  left: var(--tk-space-2);
  padding: 0 5px;
  color: var(--tk-assistant-on-accent);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 1.6;
  background: var(--tk-color-danger);
  border-radius: var(--tk-radius-tag);
}

.program-card-item__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 14px var(--tk-space-4) 12px;
}

.program-card-item__title {
  display: -webkit-box;
  overflow: hidden;
  color: var(--tk-assistant-ink);
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  line-height: 1.45;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  transition: color var(--tk-assistant-motion-fast) ease;
}

.program-card-item__meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.program-card-item__venue {
  overflow: hidden;
  color: var(--tk-assistant-muted);
  font-size: var(--tk-font-xs);
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.program-card-item__time {
  color: var(--tk-assistant-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-xs);
  font-variant-numeric: var(--tk-money-font-variant);
  line-height: 1.5;
  white-space: nowrap;
}

.program-card-item__footer {
  display: flex;
  gap: var(--tk-space-2);
  align-items: center;
  margin-top: auto;
  padding-top: var(--tk-space-2);
  border-top: 1px solid var(--tk-assistant-hairline);
}

.program-card-item__favorite {
  margin-left: auto;
}

.program-card-item__price {
  min-width: 0;
  overflow: hidden;
  color: var(--tk-assistant-accent);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-lg);
  font-weight: 700;
  font-variant-numeric: var(--tk-money-font-variant);
  line-height: 1.2;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;

  em {
    margin-left: var(--tk-space-1);
    color: var(--tk-assistant-muted);
    font-family: var(--tk-font-sans);
    font-size: var(--tk-font-badge);
    font-style: normal;
    font-weight: 400;
  }
}

.program-card-item__price--range {
  font-size: var(--tk-font-card-title);
  font-weight: 600;
}

.program-card-item__price--muted,
.program-card-item--sold-out:hover .program-card-item__price {
  color: var(--tk-assistant-muted);
}

@media (prefers-reduced-motion: reduce) {
  .program-card-item,
  .program-card-item__title,
  .program-card-item__poster :deep(img) {
    transition: none;
  }

  .program-card-item:hover {
    transform: none;
  }

  .program-card-item:hover .program-card-item__poster :deep(img) {
    transform: none;
  }
}
</style>
