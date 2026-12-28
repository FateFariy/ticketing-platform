<script lang="ts" setup>
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {RouterLink} from 'vue-router'

import type {ProgramSummaryItem} from '@/api/types/program'
import ImageWithFallback from '@/components/ImageWithFallback.vue'
import {formatPriceInteger, formatShowTime} from '@/utils/format'

interface Props {
  items: ProgramSummaryItem[]
}

const props = defineProps<Props>()

/** 自动轮播间隔，与进度条动画时长保持一致 */
const AUTOPLAY_MS = 4000
const SEASON_CN = '2026 冬季演出季'
const SEASON_EN = 'WINTER SEASON'

// 顺序由 useHomePrograms 按最近开演排好，这里只取前五个轮播位，不改动传入数组
const slides = computed<ProgramSummaryItem[]>(() => props.items.slice(0, 5))

const currentIndex = ref(0)
/** 进度条重播计数：值与下标变化时重挂 <i>，让动画从头开始 */
const progressKey = ref(0)
const hoverPaused = ref(false)
const focusPaused = ref(false)
const reduceMotion = ref(false)
let timer: number | undefined

const paused = computed(() => hoverPaused.value || focusPaused.value)

// 轮播项变少或换批时收敛下标并重启计时，避免首屏数据晚到时轮播不启动
watch(slides, (value) => {
  if (currentIndex.value >= value.length) currentIndex.value = 0
  startTimer()
})

/** 清空轮播定时器 */
function clearTimer(): void {
  if (timer !== undefined) {
    window.clearInterval(timer)
    timer = undefined
  }
}

/** 按暂停与数据情况（重新）启动轮播；进度条同步重播 */
function startTimer(): void {
  clearTimer()
  progressKey.value += 1
  if (reduceMotion.value || paused.value || slides.value.length < 2) return
  timer = window.setInterval(() => {
    currentIndex.value = (currentIndex.value + 1) % slides.value.length
  }, AUTOPLAY_MS)
}

/** 手动选择后从现在开始重新计时 */
function select(index: number): void {
  currentIndex.value = index
  startTimer()
}

function goPrevious(): void {
  if (slides.value.length === 0) return
  select((currentIndex.value - 1 + slides.value.length) % slides.value.length)
}

function goNext(): void {
  if (slides.value.length === 0) return
  select((currentIndex.value + 1) % slides.value.length)
}

/** 悬停与键盘聚焦时暂停，鼠标离开或焦点移出后恢复 */
function syncHover(value: boolean): void {
  hoverPaused.value = value
  startTimer()
}

function handleFocusIn(event: FocusEvent): void {
  const target = event.target as HTMLElement | null
  if (target?.matches(':focus-visible')) {
    focusPaused.value = true
    startTimer()
  }
}

function handleFocusOut(event: FocusEvent): void {
  const root = event.currentTarget as HTMLElement
  if (root.contains(event.relatedTarget as Node | null)) return
  focusPaused.value = false
  startTimer()
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowLeft') goPrevious()
  if (event.key === 'ArrowRight') goNext()
}

/** 演出日期拆出月、日与星期，供标题区与票根复用 */
function dateParts(value: string): { month: string; day: string; weekday: string; time: string } {
  const [date = '', weekday = '', time = ''] = formatShowTime(value).split(' ')
  const [month = '', day = ''] = date.split('-')
  return {month, day, weekday, time}
}

/** 副标题优先艺人，其次类型，最后回落到城市与场馆 */
function subtitle(item: ProgramSummaryItem): string {
  return (
    item.artists.filter(Boolean).join(' / ') ||
    item.genres.filter(Boolean).join(' · ') ||
    [item.city, item.venue].filter(Boolean).join(' · ')
  )
}

function flagText(item: ProgramSummaryItem): string {
  const genre = item.genres.filter(Boolean)[0]
  return genre ? `本周主推 · ${genre}` : '本周主推'
}

function dateText(item: ProgramSummaryItem): string {
  const {month, day, weekday} = dateParts(item.showTime)
  if (!month || !day) return ''
  return `${Number(month)} 月 ${Number(day)} 日 ${weekday}`
}

function ticketDate(item: ProgramSummaryItem): string {
  const {month, day} = dateParts(item.showTime)
  return month && day ? `${month}.${day}` : ''
}

function ticketTime(item: ProgramSummaryItem): string {
  const {weekday, time} = dateParts(item.showTime)
  return [weekday, time].filter(Boolean).join(' ')
}

function seasonEn(item: ProgramSummaryItem): string {
  return item.city ? `${SEASON_EN} · ${item.city}` : SEASON_EN
}

function pad(value: number): string {
  return String(value).padStart(2, '0')
}

onMounted(() => {
  reduceMotion.value = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  startTimer()
})

onBeforeUnmount(clearTimer)
</script>

<template>
  <section
    :class="{ 'hero--paused': paused }"
    aria-label="本周主推"
    aria-roledescription="carousel"
    class="hero"
    @focusin="handleFocusIn"
    @focusout="handleFocusOut"
    @keydown="handleKeydown"
    @mouseenter="syncHover(true)"
    @mouseleave="syncHover(false)"
  >
    <div v-if="slides.length > 0" class="hero__slides">
      <article
        v-for="(slide, index) in slides"
        :key="slide.programId"
        :aria-label="`第 ${index + 1} 张，共 ${slides.length} 张`"
        :class="{ 'is-active': index === currentIndex }"
        aria-roledescription="slide"
        class="hero__slide"
        role="group"
      >
        <div class="hero__copy">
          <div class="hero__masthead">
            <span class="hero__flag">{{ flagText(slide) }}</span>
            <span class="hero__season-cn">{{ SEASON_CN }}</span>
            <i></i>
            <span class="hero__season-en">{{ seasonEn(slide) }}</span>
          </div>
          <div aria-hidden="true" class="hero__ghost">{{ pad(index + 1) }}</div>
          <div class="hero__title-row">
            <h2 :class="{ 'is-long': slide.title.length > 8 }" class="hero__title">
              <span>{{ slide.title }}</span>
              <em>{{ subtitle(slide) }}</em>
            </h2>
          </div>
          <div class="hero__meta">
            <div class="hero__cell">
              <small>DATE</small>
              <b>{{ dateText(slide) }}</b>
            </div>
            <div class="hero__cell">
              <small>VENUE</small>
              <b>{{ slide.venue }}</b>
            </div>
            <div class="hero__cell">
              <small>PRICE</small>
              <b class="hero__num">¥{{ formatPriceInteger(slide.minPrice) }}<em>起</em></b>
            </div>
          </div>
        </div>

        <RouterLink
          :aria-label="`查看演出详情：${slide.title}`"
          :to="`/programs/${slide.programId}`"
          class="hero__figure"
        >
          <div class="hero__frame">
            <div class="hero__shot">
              <ImageWithFallback :alt="slide.title" :src="slide.imageUrl" loading="eager"/>
            </div>
            <div class="hero__ticket">
              <b>{{ ticketDate(slide) }}</b>
              <div class="hero__ticket-info">
                <span>{{ ticketTime(slide) }}</span>
                <span>{{ slide.city }}</span>
              </div>
              <div class="hero__ticket-stub"><small>ADMIT ONE</small></div>
            </div>
          </div>
        </RouterLink>
      </article>
    </div>

    <p v-else class="hero__empty">暂无推荐的演出</p>

    <div v-if="slides.length > 1" class="hero__pager">
      <div aria-label="选择主推演出" class="hero__tabs" role="tablist">
        <button
          v-for="(slide, index) in slides"
          :key="slide.programId"
          :aria-label="`第 ${index + 1} 张：${slide.title}`"
          :aria-selected="index === currentIndex"
          :class="{ 'is-active': index === currentIndex }"
          class="hero__tab"
          role="tab"
          type="button"
          @click="select(index)"
        >
          <i :key="progressKey"></i>
        </button>
      </div>
    </div>
  </section>
</template>

<style lang="scss" scoped>
.hero {
  position: relative;
  height: 468px;
  overflow: hidden;
  color: var(--tk-color-text);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: 2px;

  // 左侧文案区的竖向细格线，模拟节目单栅格

  &::before {
    position: absolute;
    inset: 0 auto 0 0;
    width: calc(100% - 340px);
    background-image: linear-gradient(to right, rgb(18 19 22 / 5%) 1px, transparent 1px);
    background-size: calc(100% / 8) 100%;
    pointer-events: none;
    content: '';
    mask-image: linear-gradient(to bottom, #000, rgb(0 0 0 / 6%));
  }
}

.hero__slides {
  position: relative;
  display: grid;
  // 固定行高，避免海报固有宽高比撑高自动行，使海报与票根超出轮播被裁剪
  grid-template-rows: minmax(0, 1fr);
  height: 100%;
}

.hero__slide {
  display: grid;
  grid-area: 1 / 1;
  grid-template-columns: minmax(0, 1fr) 340px;
  grid-template-rows: minmax(0, 1fr);
  height: 100%;
  visibility: hidden;
  opacity: 0;
  transition: opacity 0.4s ease,
  visibility 0s linear 0.4s;

  &.is-active {
    visibility: visible;
    opacity: 1;
    transition: opacity 0.4s ease;
  }
}

.hero__copy {
  position: relative;
  z-index: 2;
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 30px 36px 68px 38px;
}

.hero__masthead {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: 11px;
  letter-spacing: 1.4px;
  opacity: 0;
  transform: translateY(10px);
  transition: opacity 0.3s ease,
  transform 0.3s ease;

  i {
    flex: 1;
    min-width: var(--tk-space-3);
    height: 1px;
    background: var(--tk-color-border);
  }
}

.hero__flag {
  padding: 3px 8px 4px;
  color: var(--tk-color-on-primary);
  font-family: var(--tk-font-sans);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.6px;
  white-space: nowrap;
  background: var(--tk-color-primary);
  border-radius: 2px;
}

.hero__season-cn {
  color: var(--tk-color-text);
  font-family: var(--tk-font-sans);
  font-size: var(--tk-font-xs);
  letter-spacing: 0.8px;
  white-space: nowrap;
}

.hero__season-en {
  white-space: nowrap;
}

.hero__ghost {
  position: absolute;
  top: 62px;
  right: 14px;
  color: transparent;
  font-family: var(--tk-font-num);
  font-size: 150px;
  font-weight: 700;
  line-height: 0.78;
  letter-spacing: -6px;
  pointer-events: none;
  user-select: none;
  opacity: 0;
  transform: translateX(-14px);
  transition: opacity 0.3s ease,
  transform 0.3s ease;
  -webkit-text-stroke: 1px rgb(18 19 22 / 16%);
}

.hero__title-row {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: flex-end;
  gap: var(--tk-space-4);
  margin: auto 0 0;
  opacity: 0;
  transform: translateY(18px);
  transition: opacity 0.3s ease,
  transform 0.3s ease;
}

.hero__title {
  min-width: 0;
  margin: 0;

  span {
    display: -webkit-box;
    overflow: hidden;
    font-family: var(--tk-font-serif);
    font-size: 62px;
    font-weight: 900;
    line-height: 1.06;
    letter-spacing: 0.5px;
    text-wrap: balance;
    -webkit-box-orient: vertical;
    box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }

  // 长标题降一档字号，避免撑破 468px 高的主推区

  &.is-long span {
    font-size: 44px;
    line-height: 1.14;
  }

  em {
    display: block;
    margin-top: 10px;
    overflow: hidden;
    color: var(--tk-color-text-secondary);
    font-family: var(--tk-font-sans);
    font-size: 17px;
    font-style: normal;
    font-weight: 500;
    letter-spacing: 0.6px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.hero__meta {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: flex-end;
  gap: var(--tk-space-5);
  margin-top: 18px;
  // 票根压在文案区右下角，预留出它的横向空间，避免长场馆名被压住
  padding-top: 14px;
  padding-right: 132px;
  border-top: 1px solid var(--tk-color-ink);
  opacity: 0;
  transform: translateY(14px);
  transition: opacity 0.3s ease,
  transform 0.3s ease;
}

.hero__cell {
  min-width: 0;

  small {
    display: block;
    margin-bottom: 4px;
    color: var(--tk-color-ink-3);
    font-family: var(--tk-font-num);
    font-size: 10px;
    letter-spacing: 1.4px;
  }

  b {
    display: block;
    overflow: hidden;
    font-size: var(--tk-font-chip);
    font-weight: 500;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.hero__cell .hero__num {
  color: var(--tk-color-ink);
  font-family: var(--tk-font-num);
  font-size: 26px;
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

.hero__slide.is-active {
  .hero__masthead {
    opacity: 1;
    transform: none;
    transition: opacity 0.5s ease 0.08s,
    transform 0.6s cubic-bezier(0.16, 1, 0.3, 1) 0.08s;
  }

  .hero__ghost {
    opacity: 1;
    transform: none;
    transition: opacity 0.7s ease 0.12s,
    transform 0.8s cubic-bezier(0.16, 1, 0.3, 1) 0.12s;
  }

  .hero__title-row {
    opacity: 1;
    transform: none;
    transition: opacity 0.55s ease 0.14s,
    transform 0.65s cubic-bezier(0.16, 1, 0.3, 1) 0.14s;
  }

  .hero__meta {
    opacity: 1;
    transform: none;
    transition: opacity 0.5s ease 0.22s,
    transform 0.6s cubic-bezier(0.16, 1, 0.3, 1) 0.22s;
  }
}

.hero__figure {
  position: relative;
  display: block;
  height: 100%;
  padding: 26px 26px 26px 0;
}

.hero__frame {
  position: relative;
  height: 100%;

  // 海报背后错位的钴蓝色块

  &::before {
    position: absolute;
    top: -12px;
    right: -12px;
    width: 56%;
    height: 60%;
    background: var(--tk-color-primary);
    border-radius: 2px;
    content: '';
  }
}

.hero__shot {
  position: relative;
  z-index: 1;
  height: 100%;
  overflow: hidden;
  background: var(--tk-color-divider);
  border-radius: 2px;
  clip-path: inset(100% 0 0 0);
  transition: clip-path 0.45s ease;

  :deep(img) {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center;
    transform: scale(1.08);
    transition: transform 1.1s cubic-bezier(0.16, 1, 0.3, 1);
  }
}

.hero__slide.is-active .hero__shot {
  clip-path: inset(0 0 0 0);
  transition: clip-path 0.85s cubic-bezier(0.16, 1, 0.3, 1) 0.04s;

  :deep(img) {
    transform: scale(1);
  }
}

.hero__slide.is-active .hero__figure:hover .hero__shot :deep(img) {
  transform: scale(1.035);
}

.hero__ticket {
  position: absolute;
  bottom: 4px;
  left: -146px;
  z-index: 3;
  display: grid;
  grid-template-columns: auto 1fr 44px;
  column-gap: var(--tk-space-3);
  align-items: center;
  padding: 10px 0 10px 14px;
  color: var(--tk-color-ink);
  background: var(--tk-color-acid);
  filter: drop-shadow(0 10px 16px rgb(18 19 22 / 20%));
  opacity: 0;
  transform: translateY(14px) rotate(-4deg);
  transition: opacity 0.3s ease,
  transform 0.35s ease;
  mask: radial-gradient(circle 7px at calc(100% - 44px) 0, transparent 6px, #000 6.8px) top / 100% 51% no-repeat,
  radial-gradient(circle 7px at calc(100% - 44px) 100%, transparent 6px, #000 6.8px) bottom / 100% 51% no-repeat;

  b {
    font-family: var(--tk-font-num);
    font-size: 34px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    line-height: 0.9;
    letter-spacing: -0.5px;
  }
}

.hero__ticket-info {
  span {
    display: block;
    font-size: 11px;
    font-weight: 600;
    line-height: 1.55;
    white-space: nowrap;

    &:last-child {
      font-weight: 500;
    }
  }
}

.hero__ticket-stub {
  display: grid;
  align-self: stretch;
  place-items: center;
  margin: -10px 0;
  padding: 10px 0 10px 8px;
  border-left: 1px dashed rgb(18 19 22 / 35%);

  small {
    font-family: var(--tk-font-num);
    font-size: 9px;
    font-weight: 700;
    letter-spacing: 2px;
    white-space: nowrap;
    writing-mode: vertical-rl;
  }
}

.hero__slide.is-active .hero__ticket {
  opacity: 1;
  transform: rotate(-2deg);
  transition: opacity 0.35s ease 0.26s,
  transform 0.7s cubic-bezier(0.16, 1, 0.3, 1) 0.26s;
}

.hero__slide.is-active .hero__figure:hover .hero__ticket {
  transform: rotate(0) translateY(-3px);
}

.hero__pager {
  position: absolute;
  right: 376px;
  bottom: 13px;
  left: 38px;
  z-index: 5;
  display: flex;
  align-items: center;
  gap: var(--tk-space-5);
}

.hero__tabs {
  display: flex;
  align-items: center;
  gap: var(--tk-space-2);
  min-width: 0;
}

.hero__tab {
  position: relative;
  width: 56px;
  height: 28px;
  padding: 0;
  background: none;
  border: 0;
  cursor: pointer;

  &::before {
    position: absolute;
    top: 13px;
    right: 0;
    left: 0;
    height: 2px;
    background: var(--tk-color-border);
    content: '';
    transition: background 0.16s;
  }

  &:hover::before {
    background: var(--tk-color-ink-3);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
  }

  i {
    position: absolute;
    top: 13px;
    right: 0;
    left: 0;
    height: 2px;
    background: var(--tk-color-primary);
    transform: scaleX(0);
    transform-origin: left center;
  }

  &.is-active i {
    animation: tabFill 4000ms linear forwards;
  }
}

.hero--paused .hero__tab.is-active i {
  animation-play-state: paused;
}

@keyframes tabFill {
  to {
    transform: scaleX(1);
  }
}

.hero__empty {
  display: grid;
  height: 100%;
  margin: 0;
  place-items: center;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

@media (prefers-reduced-motion: reduce) {
  .hero__slide,
  .hero__slide * {
    transition: none !important;
  }

  .hero__tab.is-active i {
    animation: none;
    transform: scaleX(1);
  }
}

@media (max-width: 1024px) {
  .hero {
    height: auto;

    &::before {
      width: 100%;
    }
  }

  .hero__slide {
    grid-template-columns: minmax(0, 1fr);
  }

  .hero__copy {
    padding: var(--tk-space-6) var(--tk-space-5) var(--tk-space-4);
  }

  .hero__ghost {
    top: 40px;
    font-size: 96px;
  }

  .hero__title span {
    font-size: 38px;
  }

  .hero__figure {
    height: 320px;
    padding: 0 var(--tk-space-5) var(--tk-space-6);
  }

  .hero__pager {
    position: static;
    padding: 0 var(--tk-space-5) var(--tk-space-4);
  }
}

@media (max-width: 768px) {
  .hero__masthead {
    flex-wrap: wrap;
    row-gap: var(--tk-space-1);

    i,
    .hero__season-en {
      display: none;
    }
  }

  .hero__title span {
    font-size: 30px;
  }

  .hero__meta {
    flex-wrap: wrap;
    gap: var(--tk-space-4);
  }

  .hero__figure {
    height: 260px;
  }

  .hero__ticket {
    left: -120px;

    b {
      font-size: 28px;
    }
  }
}
</style>
