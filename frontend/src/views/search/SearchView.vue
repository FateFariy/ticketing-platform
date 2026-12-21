<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'

import { listProgramTypes, searchPrograms } from '@/api/program'
import type { ProgramSummaryItem, ProgramTypeItem, SearchProgramsReq } from '@/api/types/program'
import CitySelector from '@/components/city/CitySelector.vue'
import ProgramCard from '@/components/program/ProgramCard.vue'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { HOT_CITIES, NATIONWIDE } from '@/constants/cities'

/** 单页拉取条数 */
const PAGE_SIZE = 20
/** 一天的毫秒数 */
const MS_PER_DAY = 24 * 60 * 60 * 1000
/** 与首页检索条一致的「全部」类型哨兵 */
const ALL_GENRES = '全部'
/** 时间筛选的「全部」哨兵 */
const ALL_DATES = '全部'
/** 「不限」价格哨兵 */
const UNLIMITED_PRICE = '不限'
/** 失败提示展示时长 */
const MESSAGE_DURATION = 3000
/** 回到顶部阈值：滚动超过一屏出现 */
const BACKTOP_VISIBILITY_HEIGHT = 240

type SortField = 'default' | 'time' | 'price'
type SortDir = 'asc' | 'desc'
type DateQuick = 'all' | 'custom' | 'today' | 'tomorrow' | 'weekend' | 'month'
type DateRange = [string, string]

interface SearchConditions {
  keyword: string
  city: string
  genres: string[]
  dateFrom: string
  dateTo: string
  priceMin: string
  priceMax: string
  sort: SortField
  sortDir: SortDir
  page: number
  pageSize: number
}

interface PriceTier {
  label: string
  min: string
  max: string
}

const SORT_OPTIONS: { label: string; value: SortField }[] = [
  { label: '综合', value: 'default' },
  { label: '时间', value: 'time' },
  { label: '价格', value: 'price' },
]

const DATE_QUICK_OPTIONS: { label: string; value: DateQuick }[] = [
  { label: '今天', value: 'today' },
  { label: '明天', value: 'tomorrow' },
  { label: '本周末', value: 'weekend' },
  { label: '一个月内', value: 'month' },
]

const PRICE_TIERS: PriceTier[] = [
  { label: UNLIMITED_PRICE, min: '', max: '' },
  { label: '¥100 以下', min: '', max: '100' },
  { label: '¥100–200', min: '100', max: '200' },
  { label: '¥200–300', min: '200', max: '300' },
  { label: '¥300–500', min: '300', max: '500' },
  { label: '¥500 以上', min: '500', max: '' },
]

const route = useRoute()

/** query 的 genres 为首页传来的单值，回填为单元素数组并剔除「全部」哨兵 */
function parseQueryGenres(value: typeof route.query.genres): string[] {
  if (Array.isArray(value)) {
    return value.filter((item): item is string => typeof item === 'string' && item !== ALL_GENRES)
  }
  return typeof value === 'string' && value !== ALL_GENRES ? [value] : []
}

const conditions = reactive<SearchConditions>({
  keyword: typeof route.query.keyword === 'string' ? route.query.keyword : '',
  city: NATIONWIDE,
  genres: parseQueryGenres(route.query.genres),
  dateFrom: '',
  dateTo: '',
  priceMin: '',
  priceMax: '',
  sort: 'default',
  sortDir: 'asc',
  page: 1,
  pageSize: PAGE_SIZE,
})

const programs = ref<ProgramSummaryItem[]>([])
const total = ref(0)
const loading = ref(false)
const loadingMore = ref(false)
const failed = ref(false)
const typeTree = ref<ProgramTypeItem[]>([])
const dateRange = ref<DateRange | null>(null)
const dateQuick = ref<DateQuick>('all')
const priceTier = ref(UNLIMITED_PRICE)
const calendarOpen = ref(false)
const calendarRoot = ref<HTMLElement | null>(null)
const sentinel = ref<HTMLElement | null>(null)
const gridRef = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | undefined
/** 请求序号：只接受最新一次检索的响应，避免旧响应覆盖新结果 */
let requestSeq = 0

const hotCityOptions = [NATIONWIDE, ...HOT_CITIES.map((city) => city.name)]
const hasMore = computed(() => programs.value.length < total.value)

useStaggerReveal(gridRef, () => programs.value.length)

/** 类型树按同层顺序深度优先扁平；query 回填值始终保留，保证首页类型可回显 */
const typeOptions = computed<string[]>(() => {
  const options: string[] = []
  const walk = (nodes: ProgramTypeItem[]): void => {
    for (const node of nodes) {
      options.push(node.name)
      walk(node.children ?? [])
    }
  }
  walk(typeTree.value)
  for (const genre of conditions.genres) {
    if (!options.includes(genre)) {
      options.unshift(genre)
    }
  }
  return options
})

/** UTC+8 当天日期，不依赖宿主时区 */
function utc8Today(): string {
  return new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)
}

/** 在 YYYY-MM-DD 上平移天数 */
function shiftDate(date: string, days: number): string {
  return new Date(Date.parse(`${date}T00:00:00Z`) + days * MS_PER_DAY).toISOString().slice(0, 10)
}

/** 在 YYYY-MM-DD 上平移月份 */
function shiftMonth(date: string, months: number): string {
  const next = new Date(`${date}T00:00:00Z`)
  next.setUTCMonth(next.getUTCMonth() + months)
  return next.toISOString().slice(0, 10)
}

/** 快捷档映射到日期区间，「全部」与「自定义」由空区间表示 */
function resolveQuickRange(quick: DateQuick): DateRange | null {
  const today = utc8Today()
  switch (quick) {
    case 'all':
      return null
    case 'today':
      return [today, today]
    case 'tomorrow': {
      const tomorrow = shiftDate(today, 1)
      return [tomorrow, tomorrow]
    }
    case 'weekend': {
      // 以 UTC+8 日期的 UTC 零点取星期，避免宿主时区偏移
      const weekday = new Date(`${today}T00:00:00Z`).getUTCDay()
      const saturday = shiftDate(today, (6 - weekday + 7) % 7)
      return [saturday, shiftDate(saturday, 1)]
    }
    case 'month':
      return [today, shiftMonth(today, 1)]
    case 'custom':
      return null
  }
}

/** 剔除空值与哨兵，未选中排序时不携带排序字段 */
function buildRequest(): SearchProgramsReq {
  const body: SearchProgramsReq = { page: conditions.page, pageSize: conditions.pageSize }
  const keyword = conditions.keyword.trim()
  if (keyword) {
    body.keyword = keyword
  }
  if (conditions.city && conditions.city !== NATIONWIDE) {
    body.city = conditions.city
  }
  if (conditions.genres.length > 0) {
    body.genres = [...conditions.genres]
  }
  if (conditions.dateFrom && conditions.dateTo) {
    body.dateFrom = conditions.dateFrom
    body.dateTo = conditions.dateTo
  }
  if (conditions.priceMin) {
    body.priceMin = conditions.priceMin
  }
  if (conditions.priceMax) {
    body.priceMax = conditions.priceMax
  }
  if (conditions.sort !== 'default') {
    body.sort = conditions.sort
    body.sortDir = conditions.sortDir
  }
  return body
}

/** 检索：首批清空旧结果，后续页按返回顺序追加并按 programId 去重 */
async function fetchPrograms(append: boolean): Promise<void> {
  const seq = ++requestSeq
  const firstPage = conditions.page === 1
  if (firstPage) {
    loading.value = true
    failed.value = false
  } else {
    loadingMore.value = true
  }
  try {
    const resp = await searchPrograms(buildRequest())
    if (seq !== requestSeq) {
      return
    }
    total.value = resp.total
    if (append) {
      const seen = new Set(programs.value.map((item) => item.programId))
      const added = resp.programs.filter((item) => !seen.has(item.programId))
      programs.value = [...programs.value, ...added]
    } else {
      programs.value = resp.programs
    }
  } catch {
    if (seq !== requestSeq) {
      return
    }
    if (append) {
      // 回退页码，滚动到哨兵时可重试同一页
      conditions.page = Math.max(1, conditions.page - 1)
    } else {
      programs.value = []
      total.value = 0
      failed.value = true
    }
    ElMessage({
      message: '检索失败，请调整筛选后重试',
      type: 'warning',
      duration: MESSAGE_DURATION,
      showClose: false,
    })
  } finally {
    if (seq === requestSeq) {
      loading.value = false
      loadingMore.value = false
    }
  }
}

/** 所有筛选、排序与关键词变更统一从第 1 页重拉 */
function searchFromStart(): void {
  conditions.page = 1
  programs.value = []
  total.value = 0
  void fetchPrograms(false)
}

function loadMore(): void {
  if (loading.value || loadingMore.value || !hasMore.value) {
    return
  }
  conditions.page += 1
  void fetchPrograms(true)
}

async function loadTypes(): Promise<void> {
  try {
    const resp = await listProgramTypes()
    typeTree.value = resp.types ?? []
  } catch {
    typeTree.value = []
  }
}

function handleCityChange(city: string): void {
  conditions.city = city
  searchFromStart()
}

/** 「全部」清空已选类型；其余类型可多选，空选态回到「全部」 */
function toggleGenre(name: string): void {
  if (name === ALL_GENRES) {
    conditions.genres = []
  } else {
    const index = conditions.genres.indexOf(name)
    if (index >= 0) {
      conditions.genres.splice(index, 1)
    } else {
      conditions.genres.push(name)
    }
  }
  searchFromStart()
}

function handleDateQuickChange(quick: DateQuick): void {
  dateQuick.value = quick
  const range = resolveQuickRange(quick)
  dateRange.value = range
  conditions.dateFrom = range?.[0] ?? ''
  conditions.dateTo = range?.[1] ?? ''
  searchFromStart()
}

function handleDateRangeChange(value: DateRange | null): void {
  dateQuick.value = 'custom'
  conditions.dateFrom = value?.[0] ?? ''
  conditions.dateTo = value?.[1] ?? ''
  searchFromStart()
}

/** 日历面板由按钮自行开合，避免弹出层被外层的 click-outside 提前关闭 */
function toggleCalendar(): void {
  calendarOpen.value = !calendarOpen.value
}

/** 日期弹层始终传送到 body，点击其中的日期格也应视为面板内部 */
function handleDocumentClick(event: MouseEvent): void {
  if (!calendarOpen.value) {
    return
  }
  const target = event.target
  if (target instanceof Node && calendarRoot.value?.contains(target)) {
    return
  }
  if (target instanceof Element && target.closest('.el-picker__popper')) {
    return
  }
  calendarOpen.value = false
}

function handlePriceChange(label: string): void {
  priceTier.value = label
  const tier = PRICE_TIERS.find((item) => item.label === label)
  conditions.priceMin = tier?.min ?? ''
  conditions.priceMax = tier?.max ?? ''
  searchFromStart()
}

/** 重复点击同一排序档切换升降序，点击「综合」回到默认 */
function handleSortChange(value: SortField): void {
  if (value === 'default') {
    conditions.sort = 'default'
    conditions.sortDir = 'asc'
  } else if (conditions.sort === value) {
    conditions.sortDir = conditions.sortDir === 'asc' ? 'desc' : 'asc'
  } else {
    conditions.sort = value
    conditions.sortDir = 'asc'
  }
  searchFromStart()
}

function clearFilters(): void {
  conditions.keyword = ''
  conditions.city = NATIONWIDE
  conditions.genres = []
  dateRange.value = null
  dateQuick.value = 'all'
  conditions.dateFrom = ''
  conditions.dateTo = ''
  priceTier.value = UNLIMITED_PRICE
  conditions.priceMin = ''
  conditions.priceMax = ''
  conditions.sort = 'default'
  conditions.sortDir = 'asc'
  searchFromStart()
}

/** 卡片地点行按「城市 · 场馆」展示，缺失场馆时退回城市 */
function cardLocation(item: ProgramSummaryItem): string {
  return item.venue ? `${item.city} · ${item.venue}` : item.city
}

onMounted(() => {
  document.addEventListener('click', handleDocumentClick)
  void loadTypes()
  searchFromStart()
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        loadMore()
      }
    },
    { rootMargin: '200px' },
  )
  if (sentinel.value) {
    observer.observe(sentinel.value)
  }
})

watch(sentinel, (element, previous) => {
  if (previous && observer) {
    observer.unobserve(previous)
  }
  if (element && observer) {
    observer.observe(element)
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleDocumentClick)
  observer?.disconnect()
  observer = undefined
})
</script>

<template>
  <div class="search-page">
    <form class="search-bar" role="search" aria-label="搜索演出" @submit.prevent="searchFromStart">
      <span class="search-bar__icon" aria-hidden="true">
        <svg viewBox="0 0 18 18">
          <circle cx="7.8" cy="7.8" r="5.2"></circle>
          <path d="M11.7 11.7 16 16" stroke-linecap="round"></path>
        </svg>
      </span>
      <input
        v-model="conditions.keyword"
        class="search-bar__input"
        type="search"
        placeholder="搜索演出、艺人或场馆"
        aria-label="搜索演出、艺人或场馆"
      />
      <span class="search-bar__hint">支持标题 / 艺人 / 场馆 / 类型</span>
      <button class="search-bar__submit" type="submit">搜索</button>
    </form>

    <section class="filters" aria-label="筛选条件">
      <div class="filters__row">
        <span class="filters__label">城市</span>
        <div class="filters__opts">
          <button
            v-for="city in hotCityOptions"
            :key="city"
            class="filters__opt"
            :class="{ 'is-on': conditions.city === city }"
            type="button"
            :aria-pressed="conditions.city === city"
            @click="handleCityChange(city)"
          >
            {{ city }}
          </button>
          <CitySelector
            class="filters__more"
            :model-value="conditions.city"
            trigger-label="更多"
            @update:model-value="handleCityChange"
          />
        </div>
      </div>

      <div class="filters__row">
        <span class="filters__label">类型</span>
        <div class="filters__opts">
          <button
            class="filters__opt"
            :class="{ 'is-on': conditions.genres.length === 0 }"
            type="button"
            :aria-pressed="conditions.genres.length === 0"
            @click="toggleGenre(ALL_GENRES)"
          >
            {{ ALL_GENRES }}
          </button>
          <button
            v-for="name in typeOptions"
            :key="name"
            class="filters__opt"
            :class="{ 'is-on': conditions.genres.includes(name) }"
            type="button"
            :aria-pressed="conditions.genres.includes(name)"
            @click="toggleGenre(name)"
          >
            {{ name }}
          </button>
        </div>
      </div>

      <div class="filters__row">
        <span class="filters__label">时间</span>
        <div class="filters__opts">
          <button
            class="filters__opt"
            :class="{ 'is-on': dateQuick === 'all' }"
            type="button"
            :aria-pressed="dateQuick === 'all'"
            @click="handleDateQuickChange('all')"
          >
            {{ ALL_DATES }}
          </button>
          <button
            v-for="option in DATE_QUICK_OPTIONS"
            :key="option.value"
            class="filters__opt"
            :class="{ 'is-on': dateQuick === option.value }"
            type="button"
            :aria-pressed="dateQuick === option.value"
            @click="handleDateQuickChange(option.value)"
          >
            {{ option.label }}
          </button>
          <div ref="calendarRoot" class="filters__calendar">
            <button
              class="filters__cal"
              type="button"
              :aria-expanded="calendarOpen"
              @click="toggleCalendar"
            >
              <svg viewBox="0 0 16 16" aria-hidden="true">
                <rect x="2.2" y="3.4" width="11.6" height="10.2" rx="2"></rect>
                <path d="M2.2 6.6h11.6M5.6 2.2v2.4M10.4 2.2v2.4"></path>
              </svg>
              按日历
            </button>
            <div v-if="calendarOpen" class="filters__date-popover">
              <el-date-picker
                v-model="dateRange"
                type="daterange"
                value-format="YYYY-MM-DD"
                range-separator="至"
                start-placeholder="开始日期"
                end-placeholder="结束日期"
                @change="handleDateRangeChange"
              />
            </div>
          </div>
        </div>
      </div>

      <div class="filters__row">
        <span class="filters__label">价格</span>
        <div class="filters__opts">
          <button
            v-for="tier in PRICE_TIERS"
            :key="tier.label"
            class="filters__opt"
            :class="{ 'is-on': priceTier === tier.label }"
            type="button"
            :aria-pressed="priceTier === tier.label"
            @click="handlePriceChange(tier.label)"
          >
            {{ tier.label }}
          </button>
        </div>
      </div>
    </section>

    <section class="result" aria-label="检索结果">
      <div class="result__bar">
        <h1 class="result__title">搜索结果</h1>
        <span class="result__count">共 {{ total }} 个演出</span>
        <div class="result__actions">
          <div class="result__sort" role="group" aria-label="排序方式">
            <button
              v-for="option in SORT_OPTIONS"
              :key="option.value"
              class="result__sort-btn"
              :class="{
                'is-on': conditions.sort === option.value,
                'is-desc': conditions.sort === option.value && conditions.sortDir === 'desc',
              }"
              type="button"
              :aria-pressed="conditions.sort === option.value"
              @click="handleSortChange(option.value)"
            >
              {{ option.label }}<span v-if="option.value !== 'default'" class="result__caret" aria-hidden="true"></span>
            </button>
          </div>
          <span class="result__sep"></span>
          <button class="result__clear" type="button" @click="clearFilters">清空筛选</button>
        </div>
      </div>

      <div v-if="loading" class="result__loading">加载中…</div>
      <template v-else-if="programs.length > 0">
        <div ref="gridRef" class="result__grid">
          <ProgramCard
            v-for="item in programs"
            :key="item.programId"
            :item="item"
            :badge="item.genres[0]"
            :location-text="cardLocation(item)"
          />
        </div>
        <div ref="sentinel" class="result__sentinel" aria-hidden="true"></div>
        <div class="result__load-state">
          <span v-if="loadingMore" class="result__load-text">加载中…</span>
          <span v-else-if="!hasMore" class="result__load-text">没有更多了</span>
        </div>
      </template>
      <div v-else class="result__empty">
        <p>{{ failed ? '检索失败，请调整筛选后重试' : '暂无符合条件的演出' }}</p>
        <p>共 {{ total }} 个演出</p>
      </div>
    </section>

    <el-backtop
      class="search-backtop"
      :right="24"
      :bottom="24"
      :visibility-height="BACKTOP_VISIBILITY_HEIGHT"
    />
  </div>
</template>

<style scoped lang="scss">
.search-page {
  display: flex;
  flex-direction: column;
}

.search-bar {
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  height: 52px;
  padding: 0 var(--tk-space-2) 0 18px;
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: 14px;
  box-shadow: var(--tk-shadow-search);
  transition:
    border-color 160ms ease,
    box-shadow 160ms ease;

  &:focus-within {
    border-color: var(--tk-color-field-focus-border);
    box-shadow: var(--tk-shadow-search-focus);
  }
}

.search-bar__icon {
  display: flex;
  flex: none;

  svg {
    width: 17px;
    height: 17px;
    fill: none;
    stroke: var(--tk-color-placeholder);
    stroke-width: 1.6;
  }
}

.search-bar__input {
  flex: 1 1 auto;
  min-width: 0;
  height: 100%;
  font-family: inherit;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text);
  background: none;
  border: 0;
  outline: none;

  &::placeholder {
    color: var(--tk-color-text-muted);
  }

  &::-webkit-search-cancel-button {
    display: none;
  }
}

.search-bar__hint {
  flex: none;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-placeholder);
  letter-spacing: 0.2px;
}

.search-bar__submit {
  flex: none;
  width: 92px;
  height: 38px;
  font-family: inherit;
  font-size: var(--tk-font-sm);
  font-weight: 600;
  letter-spacing: 1px;
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);
  border: 0;
  border-radius: 10px;
  cursor: pointer;
  transition: background 160ms ease;

  &:hover {
    background: var(--tk-color-accent);
  }
}

.filters {
  margin-top: var(--tk-space-2);
  padding: 12px 20px;
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: 16px;
  box-shadow: var(--tk-shadow-search);
}

.filters__row {
  display: flex;
  align-items: flex-start;
  gap: 14px;

  & + & {
    background-image: linear-gradient(
      to right,
      var(--tk-color-filter-divider) 0,
      var(--tk-color-filter-divider) 3px,
      transparent 3px,
      transparent 8px
    );
    background-repeat: repeat-x;
    background-size: 8px 1px;
  }
}

.filters__label {
  flex: none;
  width: 44px;
  font-size: var(--tk-font-chip);
  line-height: 32px;
  color: var(--tk-color-text-muted);
  letter-spacing: 2px;
}

.filters__opts {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px;
  min-height: 32px;
}

.filters__opt {
  height: 26px;
  padding: 0 11px;
  font-family: inherit;
  font-size: var(--tk-font-chip);
  line-height: 26px;
  color: var(--tk-color-text-secondary);
  white-space: nowrap;
  background: none;
  border: 0;
  border-radius: 6px;
  cursor: pointer;
  transition:
    color 140ms ease,
    background 140ms ease;

  &:hover {
    color: var(--tk-color-primary);
    background: var(--tk-color-field);
  }

  &.is-on {
    font-weight: 500;
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);
  }

  &.is-on:hover {
    background: var(--tk-color-accent);
  }
}

.filters__more {
  :deep(.city-selector__trigger) {
    display: inline-flex;
    align-items: center;
    gap: var(--tk-space-1);
    height: 26px;
    padding: 0 var(--tk-space-2);
    font-family: inherit;
    font-size: var(--tk-font-xs);
    line-height: 26px;
    color: var(--tk-color-text-muted);
    background: none;
    border: 0;
    border-radius: 6px;
    cursor: pointer;
    transition:
      color 140ms ease,
      background 140ms ease;

    &:hover {
      color: var(--tk-color-primary);
      background: var(--tk-color-field);
    }
  }

  :deep(.city-selector__arrow) {
    font-size: 10px;
    color: inherit;
  }
}

.filters__cal {
  display: inline-flex;
  align-items: center;
  gap: var(--tk-space-1);
  height: 26px;
  padding: 0 var(--tk-space-2);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-primary);
  background: none;
  border: 0;
  border-radius: 6px;
  cursor: pointer;
  transition: background 140ms ease;

  svg {
    width: 13px;
    height: 13px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.5;
  }

  &:hover {
    background: var(--tk-color-selected-soft);
  }
}

.filters__calendar {
  position: relative;
  display: inline-flex;
}

.filters__date-popover {
  position: absolute;
  top: calc(100% + var(--tk-space-2));
  left: 0;
  z-index: 20;
  padding: var(--tk-space-3);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: 12px;
  box-shadow: var(--tk-shadow-panel);
}

.result {
  margin-top: 15px;
}

.result__bar {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 30px;
}

.result__title {
  margin: 0;
  font-size: var(--tk-font-lg);
  font-weight: 600;
  line-height: 28px;
  color: var(--tk-color-text);
  letter-spacing: 0.2px;
}

.result__count {
  padding-left: 12px;
  font-size: 12.5px;
  line-height: 16px;
  color: var(--tk-color-text-muted);
  border-left: 1px solid var(--tk-color-border);
}

.result__actions {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-left: auto;
}

.result__sort {
  display: flex;
  gap: 2px;
  padding: 4px;
  background: var(--tk-color-divider);
  border-radius: 8px;
}

.result__sort-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 63px;
  height: 22px;
  padding: 0 13px;
  font-family: inherit;
  font-size: 12.5px;
  color: var(--tk-color-text-secondary);
  background: none;
  border: 0;
  border-radius: 6px;
  cursor: pointer;
  transition:
    color 140ms ease,
    background 140ms ease;

  &:hover {
    color: var(--tk-color-primary);
  }

  &.is-on {
    color: var(--tk-color-accent);
    background: var(--tk-color-panel);
    box-shadow: var(--tk-shadow-modal);
  }
}

.result__caret {
  display: none;
  width: 0;
  height: 0;
  margin-left: 4px;
  border-right: 4px solid transparent;
  border-bottom: 5px solid currentColor;
  border-left: 4px solid transparent;

  .result__sort-btn.is-on & {
    display: block;
  }

  .result__sort-btn.is-desc & {
    border-top: 5px solid currentColor;
    border-bottom: 0;
  }
}

.result__sep {
  width: 1px;
  height: 14px;
  background: var(--tk-color-border);
}

.result__clear {
  padding: 0;
  font-family: inherit;
  font-size: 12.5px;
  color: var(--tk-color-text-secondary);
  background: none;
  border: 0;
  cursor: pointer;
  transition: color 140ms ease;

  &:hover {
    color: var(--tk-color-primary);
  }
}

.result__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, 252px);
  justify-content: center;
  column-gap: 64px;
  row-gap: 24px;
  width: 100%;
  max-width: 1200px;
  margin: 14px auto 0;
}

.result__loading,
.result__empty {
  padding: var(--tk-space-8) 0;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text-muted);
  text-align: center;
}

.result__empty p {
  margin: var(--tk-space-1) 0;
}

.result__sentinel {
  height: 1px;
}

.result__load-state {
  display: flex;
  justify-content: center;
  min-height: var(--tk-space-8);
  padding: var(--tk-space-4) 0;
}

.result__load-text {
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text-muted);
}

.search-backtop {
  width: 48px;
  height: 48px;
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: 50%;
  box-shadow: var(--tk-shadow-modal);

  :deep(.el-backtop__icon) {
    width: 16px;
    height: 16px;
    fill: none;
    stroke: var(--tk-color-primary);
    stroke-width: 1.8;
  }

  &:hover {
    background: var(--tk-color-primary);
    border-color: var(--tk-color-primary);

    :deep(.el-backtop__icon) {
      stroke: var(--tk-color-on-primary);
    }
  }
}

@media (max-width: 1024px) {
  .result__grid {
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    column-gap: var(--tk-space-6);
  }
}

@media (max-width: 640px) {
  .result__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: var(--tk-space-3);
    row-gap: var(--tk-space-4);
  }

  .result__bar {
    height: auto;
    flex-wrap: wrap;
  }

  .result__actions {
    margin-left: 0;
  }
}
</style>
