<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'

import type { ProgramSummaryItem } from '@/api/types/program'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import { formatPriceInteger } from '@/utils/format'

interface Props {
  items: ProgramSummaryItem[]
}

const props = defineProps<Props>()

// 复制后按开售时间倒序排列，取前三个作为轮播位，不改动传入数组
const slides = computed<ProgramSummaryItem[]>(() =>
  [...props.items].sort((a, b) => b.saleStartTime.localeCompare(a.saleStartTime)).slice(0, 3),
)

const currentIndex = ref(0)

const imageFallback = ref(true)

// 切换幻灯片时重置占位态，由新图片的 load/error 重新判定
watch(currentIndex, () => {
  imageFallback.value = true
})

// 轮播项变少或换批时收敛下标，避免指向已不存在的幻灯片
watch(slides, (value) => {
  if (currentIndex.value >= value.length) currentIndex.value = 0
})

const current = computed<ProgramSummaryItem | undefined>(() => slides.value[currentIndex.value])
const location = computed(() =>
  current.value ? [current.value.city, current.value.venue].filter(Boolean).join(' · ') : '',
)
// 横幅右上的大字日期，取演出时间的月日
const dateLabel = computed(() => {
  const showTime = current.value?.showTime ?? ''
  const parts = showTime.slice(5, 10).split('-')
  return parts.length === 2 ? `${parts[0]}.${parts[1]}` : ''
})
const timeLabel = computed(() => {
  const showTime = current.value?.showTime ?? ''
  return showTime.length >= 16 ? showTime.slice(11, 16) : ''
})

function goPrevious(): void {
  if (slides.value.length === 0) return
  currentIndex.value = (currentIndex.value - 1 + slides.value.length) % slides.value.length
}

function goNext(): void {
  if (slides.value.length === 0) return
  currentIndex.value = (currentIndex.value + 1) % slides.value.length
}

function goTo(index: number): void {
  currentIndex.value = index
}
</script>

<template>
  <section
    class="carousel"
    :class="{ 'carousel--fallback': imageFallback }"
    aria-label="主推演出轮播"
  >
    <template v-if="current">
      <RouterLink class="carousel__slide" :to="'/programs/' + current.programId">
        <ImageWithFallback
          :src="current.imageUrl"
          :alt="current.title"
          @fallback-change="imageFallback = $event"
        />
        <div class="carousel__scrim" aria-hidden="true"></div>

        <span class="carousel__badge">本周主推</span>

        <div class="carousel__content">
          <h2 class="carousel__title">{{ current.title }}</h2>
          <p class="carousel__meta">{{ location }}</p>
          <p class="carousel__pricing">
            <span class="carousel__price">¥{{ formatPriceInteger(current.minPrice) }} 起</span>
          </p>
        </div>

        <div class="carousel__date">
          <span class="carousel__date-divider" aria-hidden="true"></span>
          <span class="carousel__date-day">{{ dateLabel }}</span>
          <span class="carousel__date-time">{{ timeLabel }}</span>
        </div>
      </RouterLink>

      <div class="carousel__dots" aria-label="轮播指示点">
        <button
          v-for="(slide, index) in slides"
          :key="slide.programId"
          class="carousel__dot"
          :class="{ 'carousel__dot--active': index === currentIndex }"
          type="button"
          :aria-label="'第 ' + (index + 1) + ' 张'"
          :aria-current="index === currentIndex"
          @click="goTo(index)"
        />
      </div>

      <div v-if="slides.length > 1" class="carousel__arrows">
        <button class="carousel__arrow" type="button" aria-label="上一张" @click="goPrevious">
          ‹
        </button>
        <button class="carousel__arrow" type="button" aria-label="下一张" @click="goNext">›</button>
      </div>
    </template>

    <div v-else class="carousel__skeleton" aria-hidden="true">
      <span class="carousel__badge">本周主推</span>
      <div class="carousel__dots">
        <span class="carousel__dot carousel__dot--active"></span>
        <span class="carousel__dot"></span>
        <span class="carousel__dot"></span>
      </div>
      <div class="carousel__arrows">
        <span class="carousel__arrow">‹</span>
        <span class="carousel__arrow">›</span>
      </div>
    </div>
  </section>
</template>

<style scoped lang="scss">
.carousel {
  position: relative;
  display: grid;
  grid-template: 1fr / 1fr;
  min-height: 0;
  overflow: hidden;
  color: var(--tk-color-on-brand);

  &--fallback {
    color: var(--tk-color-text);

    // 占位提示按容器高度下移，避开顶部角标、日期与居中文案
    :deep(.image-with-fallback__fallback) {
      transform: translateY(18%);
    }

    .carousel__scrim {
      display: none;
    }

    .carousel__badge {
      color: var(--tk-color-accent);
      background: var(--tk-color-pill-bg);
      border-color: var(--tk-color-border);
    }

    .carousel__title,
    .carousel__meta,
    .carousel__date-time {
      color: var(--tk-color-text-secondary);
    }

    .carousel__title {
      color: var(--tk-color-text);
    }

    .carousel__price {
      color: var(--tk-color-primary);
    }

    .carousel__date-divider {
      background: var(--tk-color-border);
    }

    .carousel__dot {
      background: var(--tk-color-border);

      &--active {
        background: var(--tk-color-text-secondary);
      }

      &:focus-visible {
        outline-color: var(--tk-color-text-secondary);
      }
    }

    .carousel__arrow {
      color: var(--tk-color-text-secondary);
      background: var(--tk-color-pill-bg);
      border-color: var(--tk-color-border);

      &:hover {
        background: var(--tk-color-divider);
      }

      &:focus-visible {
        outline-color: var(--tk-color-text-secondary);
      }
    }
  }
}

.carousel__slide,
.carousel__skeleton {
  position: absolute;
  inset: 0;
  display: block;
  min-height: 0;
  color: inherit;
  text-decoration: none;
}

.carousel__slide:focus-visible {
  outline: 2px solid var(--tk-color-primary);
  outline-offset: -2px;
}

.carousel__scrim {
  position: absolute;
  inset: 0;
  background: var(--tk-gradient-banner);
  pointer-events: none;
}

.carousel__badge {
  position: absolute;
  top: 12%;
  left: 5%;
  display: flex;
  align-items: center;
  height: 24px;
  padding: 0 var(--tk-space-3);
  font-size: var(--tk-font-xs);
  color: var(--tk-color-on-brand-accent);
  background: rgb(255 255 255 / 6%);
  border: 1px solid rgb(255 255 255 / 22%);
  border-radius: 12px;
}

.carousel__content {
  position: absolute;
  top: 28%;
  left: 5%;
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-3);
  max-width: 62%;
}

.carousel__title {
  margin: 0;
  font-size: var(--tk-font-2xl);
  font-weight: 700;
  line-height: 43px;
}

.carousel__meta {
  margin: 0;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-on-brand);
}

.carousel__pricing {
  display: flex;
  align-items: baseline;
  gap: var(--tk-space-1);
  margin: 0;
}

.carousel__price {
  font-size: var(--tk-font-price-lg);
  font-weight: 600;
  color: var(--tk-color-primary-light);
}

.carousel__date {
  position: absolute;
  top: 10%;
  right: 5%;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}

.carousel__date-divider {
  width: 56px;
  height: 1px;
  margin-bottom: 16px;
  background: rgb(255 255 255 / 24%);
}

.carousel__date-day {
  font-size: var(--tk-font-3xl);
  font-weight: 700;
  line-height: 56px;
}

.carousel__date-time {
  margin-top: var(--tk-space-2);
  font-size: var(--tk-font-weekday);
  color: var(--tk-color-on-brand);
}

.carousel__dots {
  position: absolute;
  bottom: 8%;
  left: 5%;
  z-index: 1;
  display: flex;
  gap: var(--tk-space-2);
}

.carousel__dot {
  width: 24px;
  height: 6px;
  padding: 0;
  background: rgb(255 255 255 / 28%);
  border: none;
  border-radius: 3px;
  cursor: pointer;

  &--active {
    width: 32px;
    background: var(--tk-color-on-brand);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-on-brand);
  }
}

.carousel__arrows {
  position: absolute;
  right: 4.5%;
  bottom: 7%;
  z-index: 1;
  display: flex;
  gap: 10px;
  // 圆角边缘命中的是容器，避免落到 cursor: auto 出现文本光标
  cursor: pointer;
}

.carousel__arrow {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  padding: 0;
  font-size: var(--tk-font-lg);
  color: var(--tk-color-on-brand);
  background: rgb(255 255 255 / 8%);
  border: 1px solid rgb(255 255 255 / 26%);
  border-radius: 18px;
  cursor: pointer;
  // 连续点击时不要把箭头字符选成文本，避免闪烁的输入光标
  user-select: none;

  &:hover {
    background: rgb(255 255 255 / 20%);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-on-brand);
  }
}

@media (max-width: 1024px) {
  .carousel__slide,
  .carousel__skeleton {
    position: relative;
    inset: auto;
    aspect-ratio: 880 / 336;
  }
}

@media (max-width: 768px) {
  .carousel__slide,
  .carousel__skeleton {
    aspect-ratio: 4 / 3;
  }

  .carousel__badge {
    top: var(--tk-space-4);
    left: var(--tk-space-4);
  }

  .carousel__date {
    top: var(--tk-space-4);
    right: var(--tk-space-4);
  }

  .carousel__content {
    top: var(--tk-space-6);
    left: var(--tk-space-4);
    max-width: 80%;
  }

  .carousel__title {
    font-size: var(--tk-font-xl);
  }

  .carousel__date-day {
    font-size: var(--tk-font-xl);
  }

  .carousel__dots,
  .carousel__arrows {
    bottom: var(--tk-space-2);
  }

  .carousel__dots {
    left: var(--tk-space-4);
  }

  .carousel__arrows {
    right: var(--tk-space-4);
  }
}
</style>
