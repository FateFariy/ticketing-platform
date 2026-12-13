import { computed, ref } from 'vue'
import type { ComputedRef, Ref } from 'vue'

import { BizError } from '@/api/http'
import { getProgramDetail, getRemain } from '@/api/program'
import type {
  ProgramCategoryItem,
  ProgramDetailItem,
  ShowTimeItem,
} from '@/api/types/program'

/** 业务码：节目不存在 */
const CODE_PROGRAM_NOT_FOUND = 3001
/** 业务码：票档不存在 */
const CODE_CATEGORY_NOT_FOUND = 3007

/** 节目详情数据：详情、场次票档选择、实时余量与分层失败态 */
export interface UseProgramDetail {
  loading: Ref<boolean>
  notFound: Ref<boolean>
  failed: Ref<boolean>
  program: Ref<ProgramDetailItem | null>
  showTimes: ComputedRef<ShowTimeItem[]>
  selectedShowTimeId: Ref<string>
  categories: ComputedRef<ProgramCategoryItem[]>
  selectedCategoryId: Ref<string>
  selectedCategory: ComputedRef<ProgramCategoryItem | null>
  selectedShowTime: ComputedRef<ShowTimeItem | null>
  remain: Ref<number>
  remainCategoryId: Ref<string>
  remainLoading: Ref<boolean>
  remainFailed: Ref<boolean>
  remainOf: (category: ProgramCategoryItem) => number
  canPurchase: ComputedRef<boolean>
  loadDetail: () => Promise<void>
  selectShowTime: (showTimeId: string) => void
  selectCategory: (ticketCategoryId: string) => void
  retryRemain: () => Promise<void>
}

/** 节目详情加载、场次票档选择与实时余量状态 */
export function useProgramDetail(programId: string): UseProgramDetail {
  const loading: Ref<boolean> = ref(false)
  const notFound: Ref<boolean> = ref(false)
  const failed: Ref<boolean> = ref(false)
  const program: Ref<ProgramDetailItem | null> = ref<ProgramDetailItem | null>(null)
  const selectedShowTimeId: Ref<string> = ref('')
  const selectedCategoryId: Ref<string> = ref('')
  const remain: Ref<number> = ref(0)
  const remainCategoryId: Ref<string> = ref('')
  const remainLoading: Ref<boolean> = ref(false)
  const remainFailed: Ref<boolean> = ref(false)

  // 余量请求序号：切换场次或票档后，旧响应的序号不再匹配，一律丢弃
  let requestSeq = 0

  const showTimes: ComputedRef<ShowTimeItem[]> = computed(
    () => program.value?.showTimes ?? []
  )
  const categories: ComputedRef<ProgramCategoryItem[]> = computed(() =>
    (program.value?.categories ?? []).filter(
      (item) => item.showTimeId === selectedShowTimeId.value
    )
  )
  const selectedCategory: ComputedRef<ProgramCategoryItem | null> = computed(
    () =>
      categories.value.find((item) => item.ticketCategoryId === selectedCategoryId.value) ?? null
  )
  const selectedShowTime: ComputedRef<ShowTimeItem | null> = computed(
    () => showTimes.value.find((item) => item.showTimeId === selectedShowTimeId.value) ?? null
  )

  /** 取票档有效余量：实时值只对应 remainCategoryId 标记的票档 */
  function remainOf(category: ProgramCategoryItem): number {
    return remainCategoryId.value === category.ticketCategoryId ? remain.value : category.remain
  }

  const canPurchase: ComputedRef<boolean> = computed(() => {
    const category = selectedCategory.value
    return (
      selectedCategoryId.value !== '' &&
      category !== null &&
      remainOf(category) > 0 &&
      !remainFailed.value
    )
  })

  // 使在途余量请求失效：没有后续查询时（如切到场次但无票档）也不允许旧响应落地
  function invalidateRemain(): void {
    requestSeq += 1
    remainLoading.value = false
  }

  // 清空余量状态：重新加载详情或切换场次时使用
  function clearRemain(): void {
    invalidateRemain()
    remain.value = 0
    remainCategoryId.value = ''
    remainFailed.value = false
  }

  /** 查询指定票档的实时余量，仅最后一次查询的结果可以写入状态 */
  async function refreshRemain(ticketCategoryId: string): Promise<void> {
    const seq = ++requestSeq
    remainLoading.value = true
    remainFailed.value = false
    try {
      const resp = await getRemain(programId, ticketCategoryId)
      if (seq !== requestSeq) {
        return
      }
      remainCategoryId.value = ticketCategoryId
      remain.value = resp.remain
      // 实时售罄时撤销选中，但保留余量值让票档区显示缺货
      if (resp.remain <= 0 && selectedCategoryId.value === ticketCategoryId) {
        selectedCategoryId.value = ''
      }
    } catch (error) {
      if (seq !== requestSeq) {
        return
      }
      const code = error instanceof BizError ? error.code : undefined
      switch (code) {
        case CODE_PROGRAM_NOT_FOUND:
        case CODE_CATEGORY_NOT_FOUND:
        default:
          // 3001/3007 与其他失败（含网络错误）一致：只进票档区内联失败态，详情保持可见
          remainFailed.value = true
      }
    } finally {
      if (seq === requestSeq) {
        remainLoading.value = false
      }
    }
  }

  // 按当前场次重选首个快照有余量的票档，并刷新实时余量
  async function selectDefaultCategory(): Promise<void> {
    selectedCategoryId.value = ''
    clearRemain()
    const firstAvailable = categories.value.find((item) => item.remain > 0)
    if (!firstAvailable) {
      return
    }
    selectedCategoryId.value = firstAvailable.ticketCategoryId
    await refreshRemain(firstAvailable.ticketCategoryId)
  }

  /** 加载节目详情；programId 非法时直接按不存在处理，不发请求 */
  async function loadDetail(): Promise<void> {
    notFound.value = false
    failed.value = false
    if (!/^\d+$/.test(programId)) {
      notFound.value = true
      return
    }
    loading.value = true
    try {
      const resp = await getProgramDetail(programId)
      program.value = resp.program
      selectedShowTimeId.value = resp.program.showTimes[0]?.showTimeId ?? ''
      await selectDefaultCategory()
    } catch (error) {
      if (error instanceof BizError && error.code === CODE_PROGRAM_NOT_FOUND) {
        notFound.value = true
      } else {
        failed.value = true
      }
    } finally {
      loading.value = false
    }
  }

  /** 切换场次：重置票档选中与余量状态，再按新场次确定默认票档 */
  function selectShowTime(showTimeId: string): void {
    if (showTimeId === selectedShowTimeId.value) {
      return
    }
    selectedShowTimeId.value = showTimeId
    void selectDefaultCategory()
  }

  /** 选择票档：仅有效余量大于零时生效，并刷新该票档实时余量 */
  function selectCategory(ticketCategoryId: string): void {
    const category = categories.value.find((item) => item.ticketCategoryId === ticketCategoryId)
    if (!category || remainOf(category) <= 0) {
      return
    }
    selectedCategoryId.value = ticketCategoryId
    void refreshRemain(ticketCategoryId)
  }

  /** 重试实时余量：优先当前选中票档，无选中时重试上次查询的票档 */
  async function retryRemain(): Promise<void> {
    const ticketCategoryId = selectedCategoryId.value || remainCategoryId.value
    if (!ticketCategoryId) {
      return
    }
    await refreshRemain(ticketCategoryId)
  }

  return {
    loading,
    notFound,
    failed,
    program,
    showTimes,
    selectedShowTimeId,
    categories,
    selectedCategoryId,
    selectedCategory,
    selectedShowTime,
    remain,
    remainCategoryId,
    remainLoading,
    remainFailed,
    remainOf,
    canPurchase,
    loadDetail,
    selectShowTime,
    selectCategory,
    retryRemain,
  }
}
