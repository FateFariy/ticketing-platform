import type {Ref} from 'vue'
import {ref} from 'vue'

import type {FavoriteItem, ListFavoriteReq, ListFavoriteResp} from '@/api/types/user'

/** 每页固定条数 */
const PAGE_SIZE = 20
/** 列表加载失败提示统一文案，不回显后端错误码 */
const LIST_FAILED_MESSAGE = '加载失败，请稍后重试'

/** 被乐观移除的条目及其原位置，用于请求失败后原位恢复 */
interface RemovedFavorite {
  item: FavoriteItem
  index: number
}

/** 收藏列表外部依赖，注入以便脱离网络层单测 */
export interface UseFavoritesDeps {
  listFavorite: (params: ListFavoriteReq) => Promise<ListFavoriteResp>
}

/** 我的收藏列表：分页、过期响应丢弃与取消收藏乐观移除 */
export interface UseFavorites {
  page: Ref<number>
  pageSize: number
  items: Ref<FavoriteItem[]>
  total: Ref<number>
  failed: Ref<boolean>
  failedMessage: Ref<string>
  loadFavorites: (keepListOnFailure?: boolean) => Promise<void>
  goToPage: (page: number) => void
  retry: () => Promise<void>
  optimisticRemove: (programId: string) => void
  settleRemove: (favorited: boolean, programId: string) => Promise<void>
}

/** 我的收藏数据层：分页、过期响应丢弃与取消收藏乐观移除 */
export function useFavorites(deps: UseFavoritesDeps): UseFavorites {
  const page: Ref<number> = ref(1)
  const items: Ref<FavoriteItem[]> = ref<FavoriteItem[]>([])
  const total: Ref<number> = ref(0)
  const failed: Ref<boolean> = ref(false)
  const failedMessage: Ref<string> = ref('')
  // 被乐观移除的卡片缓存：失败时原位恢复，成功时随静默刷新丢弃
  const removed = new Map<string, RemovedFavorite>()

  // 列表请求序号：仅最后一次请求可写入数据，过期响应一律丢弃
  let requestSeq = 0

  /** 按当前页码拉取收藏；refresh 失败时保留列表不覆盖为整页错误态 */
  async function loadFavorites(keepListOnFailure = false): Promise<void> {
    const seq = ++requestSeq
    try {
      const resp = await deps.listFavorite({page: page.value, pageSize: PAGE_SIZE})
      if (seq !== requestSeq) return
      items.value = resp.items
      total.value = resp.total
      failed.value = false
      failedMessage.value = ''
    } catch {
      if (seq !== requestSeq || keepListOnFailure) return
      failed.value = true
      failedMessage.value = LIST_FAILED_MESSAGE
    }
  }

  /** 翻页：仅更新页码并重新加载 */
  function goToPage(next: number): void {
    if (next === page.value) return
    page.value = next
    void loadFavorites()
  }

  /** 失败态重试：沿用当前页码重新加载 */
  async function retry(): Promise<void> {
    await loadFavorites()
  }

  /** 点击取消收藏后立即从当前页移除卡片，并作废旧请求防止覆盖乐观态 */
  function optimisticRemove(programId: string): void {
    requestSeq += 1
    const index = items.value.findIndex((item) => item.programId === programId)
    const item = items.value[index]
    if (!item || removed.has(programId)) return
    removed.set(programId, {item, index})
    items.value = items.value.filter((entry) => entry.programId !== programId)
    total.value = Math.max(0, total.value - 1)
  }

  /**
   * 取消收藏结算：失败回滚原位恢复卡片，成功后静默刷新当前页并对齐分页。
   * favorited 为收藏按钮结算后的最终收藏态（成功为 false，失败回滚为 true）。
   */
  async function settleRemove(favorited: boolean, programId: string): Promise<void> {
    const cached = removed.get(programId)
    if (!cached) return
    removed.delete(programId)
    if (favorited) {
      const insertAt = Math.min(cached.index, items.value.length)
      items.value.splice(insertAt, 0, cached.item)
      total.value += 1
      return
    }
    // 当前页最后一条被移除且存在更早分页时回退一页，避免出现有总数却空白的页面
    if (items.value.length === 0 && page.value > 1) {
      page.value -= 1
    }
    await loadFavorites(true)
  }

  return {
    page,
    pageSize: PAGE_SIZE,
    items,
    total,
    failed,
    failedMessage,
    loadFavorites,
    goToPage,
    retry,
    optimisticRemove,
    settleRemove,
  }
}
