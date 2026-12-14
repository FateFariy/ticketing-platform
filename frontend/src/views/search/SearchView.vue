<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'

import { listProgramTypes, searchPrograms } from '@/api/program'
import type { ProgramSummaryItem, ProgramTypeItem, SearchProgramsReq } from '@/api/types/program'
import CitySelector from '@/components/city/CitySelector.vue'
import ProgramCard from '@/components/program/ProgramCard.vue'
import { HOT_CITIES, NATIONWIDE } from '@/constants/cities'

/** 单页拉取条数 */
const PAGE_SIZE = 20
/** 一天的毫秒数 */
const MS_PER_DAY = 24 * 60 * 60 * 1000
/** 与首页检索条一致的「全部」类型哨兵 */
const ALL_GENRES = '全部'
/** 「不限」价格哨兵 */
const UNLIMITED_PRICE = '不限'
/** 失败提示展示时长 */
const MESSAGE_DURATION = 3000
/** 回到顶部阈值：滚动超过一屏出现 */
const BACKTOP_VISIBILITY_HEIGHT = window.innerHeight

type SortField = 'default' | 'time' | 'price'
type SortDir = 'asc' | 'desc'
type DateQuick = 'custom' | 'today' | 'tomorrow' | 'weekend' | 'month'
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
const dateQuick = ref<DateQuick>('custom')
const priceTier = ref(UNLIMITED_PRICE)
const sentinel = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | undefined
/** 请求序号：只接受最新一次检索的响应，避免旧响应覆盖新结果 */
let requestSeq = 0

const hotCityOptions = [NATIONWIDE, ...HOT_CITIES.map((city) => city.name)]
const hasMore = computed(() => programs.value.length < total.value)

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

/** 快捷档映射到日期区间，「自定义」由日历控件写入 */
function resolveQuickRange(quick: DateQuick): DateRange | null {
  const today = utc8Today()
  switch (quick) {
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

/** Element Plus 的 change 事件值类型较宽，收窄到快捷档枚举 */
function isDateQuick(value: unknown): value is DateQuick {
  return value === 'custom' || DATE_QUICK_OPTIONS.some((option) => option.value === value)
}

function handleDateQuickChange(value: unknown): void {
  const quick: DateQuick = isDateQuick(value) ? value : 'custom'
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

function handlePriceChange(value: unknown): void {
  const label = typeof value === 'string' ? value : UNLIMITED_PRICE
  priceTier.value = label
  const tier = PRICE_TIERS.find((item) => item.label === label)
  conditions.priceMin = tier?.min ?? ''
  conditions.priceMax = tier?.max ?? ''
  searchFromStart()
}

function toggleSortDir(): void {
  conditions.sortDir = conditions.sortDir === 'asc' ? 'desc' : 'asc'
  searchFromStart()
}

function clearFilters(): void {
  conditions.keyword = ''
  conditions.city = NATIONWIDE
  conditions.genres = []
  dateRange.value = null
  dateQuick.value = 'custom'
  conditions.dateFrom = ''
  conditions.dateTo = ''
  priceTier.value = UNLIMITED_PRICE
  conditions.priceMin = ''
  conditions.priceMax = ''
  conditions.sort = 'default'
  conditions.sortDir = 'asc'
  searchFromStart()
}

onMounted(() => {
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
  observer?.disconnect()
  observer = undefined
})
</script>

<template>
  <div class="search-page">
    <form class="search-bar" role="search" @submit.prevent="searchFromStart">
      <el-input
        v-model="conditions.keyword"
        class="search-bar__input"
        placeholder="搜索演出、艺人或场馆"
        aria-label="搜索关键词"
        clearable
      />
      <el-button class="search-bar__submit" type="primary" native-type="submit">搜索</el-button>
      <p class="search-bar__hint">支持标题、艺人、场馆与类型检索</p>
    </form>

    <section class="filters" aria-label="筛选条件">
      <div class="filters__row">
        <span class="filters__label">城市</span>
        <div class="filters__cities">
          <button
            v-for="city in hotCityOptions"
            :key="city"
            class="filters__chip"
            :class="{ 'is-active': conditions.city === city }"
            type="button"
            @click="handleCityChange(city)"
          >
            {{ city }}
          </button>
          <span class="filters__more">
            更多
            <CitySelector :model-value="conditions.city" @update:model-value="handleCityChange" />
          </span>
        </div>
      </div>

      <div class="filters__row">
        <span class="filters__label">类型</span>
        <el-checkbox-group
          v-model="conditions.genres"
          class="filters__genres"
          @change="searchFromStart"
        >
          <el-checkbox v-for="name in typeOptions" :key="name" :value="name">
            {{ name }}
          </el-checkbox>
        </el-checkbox-group>
      </div>

      <div class="filters__row">
        <span class="filters__label">时间</span>
        <el-radio-group v-model="dateQuick" class="filters__quick" @change="handleDateQuickChange">
          <el-radio-button
            v-for="option in DATE_QUICK_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </el-radio-button>
        </el-radio-group>
        <el-dropdown trigger="click" :hide-on-click="false">
          <el-button size="small">自定义日期 ▾</el-button>
          <template #dropdown>
            <div class="filters__date-popover">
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
          </template>
        </el-dropdown>
      </div>

      <div class="filters__row">
        <span class="filters__label">价格</span>
        <el-radio-group v-model="priceTier" @change="handlePriceChange">
          <el-radio-button v-for="tier in PRICE_TIERS" :key="tier.label" :value="tier.label">
            {{ tier.label }}
          </el-radio-button>
        </el-radio-group>
      </div>

      <el-button class="filters__clear" link type="primary" @click="clearFilters"
        >清空筛选</el-button
      >
    </section>

    <section class="result" aria-label="检索结果">
      <div class="result__bar">
        <div class="result__count">共 {{ total }} 个演出</div>
        <div class="result__sort">
          <span class="result__sort-label">排序</span>
          <el-radio-group v-model="conditions.sort" @change="searchFromStart">
            <el-radio-button
              v-for="option in SORT_OPTIONS"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </el-radio-button>
          </el-radio-group>
          <el-button v-if="conditions.sort !== 'default'" size="small" @click="toggleSortDir">
            {{ conditions.sortDir === 'asc' ? '升序' : '降序' }}
          </el-button>
        </div>
      </div>

      <div v-if="loading" class="result__loading">加载中…</div>
      <template v-else-if="programs.length > 0">
        <div class="result__grid">
          <ProgramCard
            v-for="item in programs"
            :key="item.programId"
            :item="item"
            :badge="item.genres[0]"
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

    <el-backtop :right="24" :bottom="24" :visibility-height="BACKTOP_VISIBILITY_HEIGHT" />
  </div>
</template>

<style scoped lang="scss">
.search-page {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
}

.search-bar {
  position: relative;
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
  padding: var(--tk-space-4);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-search);
}

.search-bar__input {
  flex: 1 1 auto;
  min-width: 0;
}

.search-bar__submit {
  flex: 0 0 auto;
  min-width: 96px;
}

.search-bar__hint {
  position: absolute;
  bottom: -20px;
  left: var(--tk-space-1);
  margin: 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-muted);
}

.filters {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-3);
  margin-top: var(--tk-space-3);
  padding: var(--tk-space-5);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
}

.filters__row {
  display: flex;
  align-items: flex-start;
  gap: var(--tk-space-4);
}

.filters__label {
  flex: 0 0 40px;
  padding-top: 6px;
  font-size: var(--tk-font-sm);
  font-weight: 600;
  color: var(--tk-color-text-secondary);
}

.filters__cities {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--tk-space-2);
}

.filters__chip {
  height: 30px;
  padding: 0 var(--tk-space-4);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  color: var(--tk-color-text-secondary);
  background: var(--tk-color-pill-bg);
  border: none;
  border-radius: 15px;
  cursor: pointer;

  &:hover {
    color: var(--tk-color-primary);
  }

  &.is-active {
    font-weight: 600;
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);
  }
}

.filters__more {
  display: inline-flex;
  align-items: center;
  gap: var(--tk-space-1);
  font-size: var(--tk-font-chip);
  color: var(--tk-color-text-muted);
}

.filters__genres {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-2);

  :deep(.el-checkbox) {
    height: 30px;
    margin-right: 0;
  }
}

.filters__quick {
  flex-wrap: wrap;
}

.filters__date-popover {
  padding: var(--tk-space-3);
}

.filters__clear {
  align-self: flex-end;
}

.result__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--tk-space-4);
  margin-bottom: var(--tk-space-4);
}

.result__count {
  font-size: var(--tk-font-md);
  font-weight: 600;
  color: var(--tk-color-text);
}

.result__sort {
  display: flex;
  align-items: center;
  gap: var(--tk-space-2);
}

.result__sort-label {
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text-secondary);
}

.result__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: calc(var(--tk-space-8) * 2);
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

@media (max-width: 1024px) {
  .result__grid {
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  }
}

@media (max-width: 640px) {
  .result__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .result__bar {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
