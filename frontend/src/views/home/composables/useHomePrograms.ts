import type {ComputedRef, Ref} from 'vue'
import {computed, ref, watch} from 'vue'

import {searchPrograms} from '@/api/program'
import type {ProgramSummaryItem, SearchProgramsReq} from '@/api/types/program'
import {NATIONWIDE, useCityStore} from '@/stores/city'

/** 单页拉取条数 */
const PAGE_SIZE = 50
/** 一天的毫秒数 */
const MS_PER_DAY = 24 * 60 * 60 * 1000

/** 将 YYYY-MM-DD 解析为 UTC 当天零点，非法日期返回 undefined */
function toUtcDayMs(date: string): number | undefined {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    return undefined
  }
  const ms = Date.parse(`${date}T00:00:00Z`)
  return Number.isNaN(ms) ? undefined : ms
}

/** UTC+8 当天日期，避免依赖宿主本地时区 */
function utc8Today(): string {
  return new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)
}

/** 按节目 ID 保留首次出现的条目 */
function uniqueByProgramId(items: ProgramSummaryItem[]): ProgramSummaryItem[] {
  const seen = new Set<string>()
  return items.filter((item) => {
    if (seen.has(item.programId)) {
      return false
    }
    seen.add(item.programId)
    return true
  })
}

/**
 * 首页节目数据：分页加载、城市切换重置，以及轮播/在售/热门派生列表
 */
export function useHomePrograms(): {
  page: Ref<number>
  programs: Ref<ProgramSummaryItem[]>
  total: Ref<number>
  hasMore: ComputedRef<boolean>
  loading: Ref<boolean>
  loadingMore: Ref<boolean>
  failed: Ref<boolean>
  loadMoreFailed: Ref<boolean>
  loadInitial: () => Promise<void>
  loadMore: () => Promise<void>
  carouselItems: ComputedRef<ProgramSummaryItem[]>
  saleItems: ComputedRef<ProgramSummaryItem[]>
  hotItems: ComputedRef<ProgramSummaryItem[]>
} {
  const cityStore = useCityStore()

  const page: Ref<number> = ref(1)
  const programs: Ref<ProgramSummaryItem[]> = ref<ProgramSummaryItem[]>([])
  const total: Ref<number> = ref(0)
  const loading: Ref<boolean> = ref(false)
  const loadingMore: Ref<boolean> = ref(false)
  const failed: Ref<boolean> = ref(false)
  const loadMoreFailed: Ref<boolean> = ref(false)

  const hasMore: ComputedRef<boolean> = computed(() => programs.value.length < total.value)

  /** 按当前城市构造检索 body，全国口径不携带 city；排序交由服务端在分页前执行，保证跨页严格升序 */
  function buildRequest(pageNumber: number): SearchProgramsReq {
    const body: SearchProgramsReq = {
      page: pageNumber,
      pageSize: PAGE_SIZE,
      sort: 'time',
      sortDir: 'asc',
    }
    if (cityStore.city !== NATIONWIDE) {
      body.city = cityStore.city
    }
    return body
  }

  /** 重置累加数据与加载状态；城市切换和首批加载共用 */
  function reset(): void {
    page.value = 1
    programs.value = []
    total.value = 0
    loading.value = false
    loadingMore.value = false
    failed.value = false
    loadMoreFailed.value = false
  }

  /** 加载首批节目 */
  async function loadInitial(): Promise<void> {
    reset()
    loading.value = true
    try {
      const resp = await searchPrograms(buildRequest(page.value))
      programs.value = resp.programs
      total.value = resp.total
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  /** 加载下一批并去重追加 */
  async function loadMore(): Promise<void> {
    if (loading.value || loadingMore.value || failed.value || !hasMore.value) {
      return
    }
    const nextPage = page.value + 1
    loadingMore.value = true
    loadMoreFailed.value = false
    try {
      const resp = await searchPrograms(buildRequest(nextPage))
      const existingIds = new Set(programs.value.map((item) => item.programId))
      const added = uniqueByProgramId(resp.programs).filter(
        (item) => !existingIds.has(item.programId),
      )
      programs.value = [...programs.value, ...added]
      page.value = nextPage
    } catch {
      loadMoreFailed.value = true
    } finally {
      loadingMore.value = false
    }
  }

  watch(
    () => cityStore.city,
    () => {
      reset()
      void loadInitial()
    },
  )

  const carouselItems: ComputedRef<ProgramSummaryItem[]> = computed(() =>
    [...programs.value]
      .filter((item) => item.showTime)
      .sort((left, right) => left.showTime.localeCompare(right.showTime))
      .slice(0, 5),
  )

  const saleItems: ComputedRef<ProgramSummaryItem[]> = computed(() => {
    const today = utc8Today()
    const todayMs = toUtcDayMs(today)
    if (todayMs === undefined) {
      return []
    }
    const carouselIds = new Set(carouselItems.value.map((item) => item.programId))
    return programs.value
      .filter((item) => {
        if (carouselIds.has(item.programId)) {
          return false
        }
        const saleDayMs = toUtcDayMs(item.saleStartTime.slice(0, 10))
        if (saleDayMs === undefined) {
          return false
        }
        const diffDays = (saleDayMs - todayMs) / MS_PER_DAY
        return diffDays >= 0 && diffDays <= 7
      })
      .sort((left, right) => left.saleStartTime.localeCompare(right.saleStartTime))
      .slice(0, 3)
  })

  const hotItems: ComputedRef<ProgramSummaryItem[]> = computed(() => {
    const saleIds = new Set(saleItems.value.map((item) => item.programId))
    return uniqueByProgramId(programs.value).filter((item) => !saleIds.has(item.programId))
  })

  return {
    page,
    programs,
    total,
    hasMore,
    loading,
    loadingMore,
    failed,
    loadMoreFailed,
    loadInitial,
    loadMore,
    carouselItems,
    saleItems,
    hotItems,
  }
}
