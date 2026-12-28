<script lang="ts" setup>
import {computed, onBeforeUnmount, onMounted, reactive, ref, watch} from 'vue'
import {useRoute} from 'vue-router'

import {listProgramTypes, searchPrograms} from '@/api/program'
import type {ProgramSummaryItem, ProgramTypeItem, SearchProgramsReq} from '@/api/types/program'
import CitySelector from '@/components/city/CitySelector.vue'
import ProgramCard from '@/components/program/ProgramCard.vue'
import {HOT_CITIES, NATIONWIDE} from '@/constants/cities'
import {useScrollSlide} from '@/composables/useScrollSlide'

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
  {label: '综合', value: 'default'},
  {label: '时间', value: 'time'},
  {label: '价格', value: 'price'},
]

const DATE_QUICK_OPTIONS: { label: string; value: DateQuick }[] = [
  {label: '今天', value: 'today'},
  {label: '明天', value: 'tomorrow'},
  {label: '本周末', value: 'weekend'},
  {label: '一个月内', value: 'month'},
]

const PRICE_TIERS: PriceTier[] = [
  {label: UNLIMITED_PRICE, min: '', max: ''},
  {label: '¥100 以下', min: '', max: '100'},
  {label: '¥100–200', min: '100', max: '200'},
  {label: '¥200–300', min: '200', max: '300'},
  {label: '¥300–500', min: '300', max: '500'},
  {label: '¥500 以上', min: '500', max: ''},
]

const route = useRoute()

/** query 的 genres 为首页传来的单值，回填为单元素数组、去重并剔除「全部」哨兵 */
function parseQueryGenres(value: typeof route.query.genres): string[] {
  const raw = Array.isArray(value) ? value : [value]
  const valid = raw.filter(
    (item): item is string => typeof item === 'string' && item !== ALL_GENRES,
  )
  return [...new Set(valid)]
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
/** 结果网格容器：首屏与滚动进场均按批次错峰，离开上沿时滑出 */
const gridRef = ref<HTMLElement | null>(null)
useScrollSlide(gridRef, {stagger: true})
let observer: IntersectionObserver | undefined
/** 请求序号：只接受最新一次检索的响应，避免旧响应覆盖新结果 */
let requestSeq = 0

const hotCityOptions = [NATIONWIDE, ...HOT_CITIES.map((city) => city.name)]
const hasMore = computed(() => programs.value.length < total.value)
/** 当前城市是否为「更多」选择器承载的非热门城市，需由触发按钮回显 */
const isMoreCityActive = computed(() => !hotCityOptions.includes(conditions.city))
/** 非热门城市时交由 CitySelector 显示 modelValue，否则固定「更多」 */
const moreTriggerLabel = computed(() => (isMoreCityActive.value ? undefined : '更多'))

/** 类型树按同层顺序深度优先扁平并按名称去重；query 回填值始终保留，保证首页类型可回显 */
const typeOptions = computed<string[]>(() => {
  const options: string[] = []
  const seen = new Set<string>()
  const walk = (nodes: ProgramTypeItem[]): void => {
    for (const node of nodes) {
      if (seen.has(node.name)) {
        continue
      }
      seen.add(node.name)
      options.push(node.name)
      walk(node.children ?? [])
    }
  }
  walk(typeTree.value)
  for (const genre of conditions.genres) {
    if (!seen.has(genre)) {
      seen.add(genre)
      options.unshift(genre)
    }
  }
  return options
})

/** UTC+8 当天日期，不依赖宿主时区 */
function utc8Today(): string {
  return new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)
}

/** 日历禁用早于 UTC+8 今天的日期；日期格为本地零点，按本地年月日取 YYYY-MM-DD */
function disablePastDate(date: Date): boolean {
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}` < utc8Today()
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
  const body: SearchProgramsReq = {page: conditions.page, pageSize: conditions.pageSize}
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
    {rootMargin: '200px'},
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
    <form aria-label="搜索演出" class="search-bar" role="search" @submit.prevent="searchFromStart">
      <span aria-hidden="true" class="search-bar__icon">
        <svg viewBox="0 0 18 18">
          <circle cx="7.8" cy="7.8" r="5.2"></circle>
          <path d="M11.7 11.7 16 16" stroke-linecap="round"></path>
        </svg>
      </span>
      <input
        v-model="conditions.keyword"
        aria-label="搜索演出、艺人或场馆"
        class="search-bar__input"
        placeholder="搜索演出、艺人或场馆"
        type="search"
      />
      <button class="search-bar__submit" type="submit">搜索 →</button>
    </form>

    <section aria-label="筛选条件" class="filters">
      <div class="filters__row">
        <span class="filters__label">城市</span>
        <div class="filters__opts">
          <button
            v-for="city in hotCityOptions"
            :key="city"
            :aria-pressed="conditions.city === city"
            :class="{ 'is-on': conditions.city === city }"
            class="filters__opt"
            type="button"
            @click="handleCityChange(city)"
          >
            {{ city }}
          </button>
          <CitySelector
            :class="{ 'is-on': isMoreCityActive }"
            :model-value="conditions.city"
            :trigger-label="moreTriggerLabel"
            class="filters__more"
            @update:model-value="handleCityChange"
          />
        </div>
      </div>

      <div class="filters__row">
        <span class="filters__label">类型</span>
        <div class="filters__opts">
          <button
            :aria-pressed="conditions.genres.length === 0"
            :class="{ 'is-on': conditions.genres.length === 0 }"
            class="filters__opt"
            type="button"
            @click="toggleGenre(ALL_GENRES)"
          >
            {{ ALL_GENRES }}
          </button>
          <button
            v-for="name in typeOptions"
            :key="name"
            :aria-pressed="conditions.genres.includes(name)"
            :class="{ 'is-on': conditions.genres.includes(name) }"
            class="filters__opt"
            type="button"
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
            :aria-pressed="dateQuick === 'all'"
            :class="{ 'is-on': dateQuick === 'all' }"
            class="filters__opt"
            type="button"
            @click="handleDateQuickChange('all')"
          >
            {{ ALL_DATES }}
          </button>
          <button
            v-for="option in DATE_QUICK_OPTIONS"
            :key="option.value"
            :aria-pressed="dateQuick === option.value"
            :class="{ 'is-on': dateQuick === option.value }"
            class="filters__opt"
            type="button"
            @click="handleDateQuickChange(option.value)"
          >
            {{ option.label }}
          </button>
          <div ref="calendarRoot" class="filters__calendar">
            <button
              :aria-expanded="calendarOpen"
              class="filters__cal"
              type="button"
              @click="toggleCalendar"
            >
              <svg aria-hidden="true" viewBox="0 0 16 16">
                <rect height="10.2" rx="2" width="11.6" x="2.2" y="3.4"></rect>
                <path d="M2.2 6.6h11.6M5.6 2.2v2.4M10.4 2.2v2.4"></path>
              </svg>
              按日历
            </button>
            <div v-if="calendarOpen" class="filters__date-popover">
              <el-date-picker
                v-model="dateRange"
                :disabled-date="disablePastDate"
                end-placeholder="结束日期"
                range-separator="至"
                start-placeholder="开始日期"
                type="daterange"
                value-format="YYYY-MM-DD"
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
            :aria-pressed="priceTier === tier.label"
            :class="{ 'is-on': priceTier === tier.label }"
            class="filters__opt"
            type="button"
            @click="handlePriceChange(tier.label)"
          >
            {{ tier.label }}
          </button>
        </div>
      </div>
    </section>

    <section aria-label="检索结果" class="result">
      <div class="result__bar">
        <h1 class="result__title">搜索结果</h1>
        <span class="result__count">共 {{ total }} 个演出</span>
        <div class="result__actions">
          <div aria-label="排序方式" class="result__sort" role="group">
            <button
              v-for="option in SORT_OPTIONS"
              :key="option.value"
              :aria-pressed="conditions.sort === option.value"
              :class="{
                'is-on': conditions.sort === option.value,
                'is-desc': conditions.sort === option.value && conditions.sortDir === 'desc',
              }"
              class="result__sort-btn"
              type="button"
              @click="handleSortChange(option.value)"
            >
              {{
                option.label
              }}<span
              v-if="option.value !== 'default'"
              aria-hidden="true"
              class="result__caret"
            ></span>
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
            :location-text="cardLocation(item)"
          />
        </div>
        <div ref="sentinel" aria-hidden="true" class="result__sentinel"></div>
        <div class="result__load-state">
          <span v-if="loadingMore" class="result__load-text">加载中…</span>
          <span v-else-if="!hasMore" class="result__load-text">没有更多了</span>
        </div>
      </template>
      <div v-else class="result__empty">
        <p>{{ failed ? '检索失败，请调整筛选后重试' : '暂无符合条件的演出' }}</p>
      </div>
    </section>

    <el-backtop
      :bottom="24"
      :right="24"
      :visibility-height="BACKTOP_VISIBILITY_HEIGHT"
      class="search-backtop"
    />
  </div>
</template>

<style lang="scss" scoped>
.search-page {
  display: flex;
  flex-direction: column;
}

.search-bar {
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  height: 50px;
  border-bottom: 1px solid var(--tk-color-ink);
}

.search-bar__icon {
  display: flex;
  flex: none;

  svg {
    width: 18px;
    height: 18px;
    fill: none;
    stroke: var(--tk-color-text-secondary);
    stroke-width: 1.7;
  }
}

.search-bar__input {
  flex: 1 1 auto;
  min-width: 0;
  height: 100%;
  font-family: inherit;
  font-size: 15px;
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

.search-bar__submit {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  height: 36px;
  padding: 0 22px;
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  font-weight: 600;
  letter-spacing: 0.5px;
  white-space: nowrap;
  background: var(--tk-color-primary);
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: background 160ms ease;

  &:hover {
    background: var(--tk-color-primary-dark);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

.filters {
  margin-top: 10px;
}

.filters__row {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 5px 0;
  border-bottom: 1px solid var(--tk-color-divider);

  &:last-child {
    border-bottom: 0;
  }
}

.filters__label {
  flex: none;
  width: 44px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
  line-height: 30px;
  letter-spacing: 2px;
}

.filters__opts {
  display: flex;
  flex: 1 1 auto;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px;
  min-height: 30px;
}

.filters__opt {
  height: 28px;
  padding: 0 12px;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  line-height: 28px;
  white-space: nowrap;
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: color 140ms ease,
  background 140ms ease;

  &:hover {
    color: var(--tk-color-text);
    background: rgb(18 19 22 / 4.5%);
  }

  &.is-on,
  &.is-on:hover {
    color: var(--tk-color-paper);
    font-weight: 500;
    background: var(--tk-color-ink);
  }
}

.filters__more {
  :deep(.city-selector__trigger) {
    display: inline-flex;
    align-items: center;
    gap: var(--tk-space-1);
    height: 28px;
    padding: 0 10px;
    color: var(--tk-color-text-muted);
    font-family: inherit;
    font-size: var(--tk-font-xs);
    line-height: 28px;
    background: none;
    border: 0;
    border-radius: var(--tk-radius-sm);
    cursor: pointer;
    transition: color 140ms ease,
    background 140ms ease;

    &:hover {
      color: var(--tk-color-primary);
      background: rgb(30 63 255 / 6%);
    }
  }

  :deep(.city-selector__arrow) {
    color: inherit;
    font-size: var(--tk-font-xs);
  }

  &.is-on {
    :deep(.city-selector__trigger),
    :deep(.city-selector__trigger:hover) {
      color: var(--tk-color-paper);
      font-weight: 500;
      background: var(--tk-color-ink);
    }
  }
}

.filters__cal {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  color: var(--tk-color-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);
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
  margin-top: 14px;
}

.result__bar {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 40px;
}

.result__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: 28px;
  font-weight: 900;
  line-height: 36px;
  letter-spacing: 1px;
}

.result__count {
  padding-left: 12px;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  line-height: 16px;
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
}

.result__sort-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 76px;
  height: 30px;
  padding: 0;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  font-weight: 500;
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition: color 140ms ease,
  background 140ms ease;

  &:hover {
    color: var(--tk-color-text);
    background: rgb(18 19 22 / 4.5%);
  }

  &.is-on,
  &.is-on:hover {
    color: var(--tk-color-paper);
    background: var(--tk-color-ink);
  }
}

.result__caret {
  display: block;
  width: 0;
  height: 0;
  margin-left: 5px;
  border-right: 4px solid transparent;
  border-bottom: 5px solid currentColor;
  border-left: 4px solid transparent;
  opacity: 0;
  transition: opacity 140ms ease;

  .result__sort-btn.is-on & {
    opacity: 1;
  }

  .result__sort-btn.is-on.is-desc & {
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
  padding: 0 0 2px;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: none;
  border: 0;
  border-bottom: 1px solid var(--tk-color-border);
  cursor: pointer;
  transition: color 140ms ease,
  border-color 140ms ease;

  &:hover {
    color: var(--tk-color-primary);
    border-color: var(--tk-color-primary);
  }
}

.result__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  column-gap: var(--tk-space-6);
  row-gap: var(--tk-space-7);
  margin-top: 20px;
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
  width: 44px;
  height: 44px;
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: 50%;
  box-shadow: 0 8px 20px rgb(18 19 22 / 12%);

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
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .result__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: var(--tk-space-3);
    row-gap: var(--tk-space-4);
  }

  .search-bar {
    height: 44px;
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
