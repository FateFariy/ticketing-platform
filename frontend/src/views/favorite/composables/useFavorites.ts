import { ref } from 'vue'
import type { Ref } from 'vue'

import { deleteWishlist, listWishlist } from '@/api/user'
import type { WishlistItem } from '@/api/types/user'

/** 每页固定条数 */
const PAGE_SIZE = 20
/** 操作失败提示统一文案，不回显后端错误码 */
const ACTION_FAILED_MESSAGE = '操作失败，请稍后重试'
/** 列表加载失败提示统一文案，不回显后端错误码 */
const LIST_FAILED_MESSAGE = '加载失败，请稍后重试'

/** 我的收藏列表：分页、过期响应丢弃与取消收藏原地刷新 */
export interface UseFavorites {
  page: Ref<number>
  pageSize: number
  items: Ref<WishlistItem[]>
  total: Ref<number>
  failed: Ref<boolean>
  failedMessage: Ref<string>
  actionError: Ref<string>
  loadFavorites: (keepListOnFailure?: boolean) => Promise<void>
  goToPage: (page: number) => void
  retry: () => Promise<void>
  removeFavorite: (programId: string) => Promise<void>
  clearActionError: () => void
}

/** 我的收藏数据层：分页、过期响应丢弃与取消收藏原地刷新 */
export function useFavorites(): UseFavorites {
  const page: Ref<number> = ref(1)
  const items: Ref<WishlistItem[]> = ref<WishlistItem[]>([])
  const total: Ref<number> = ref(0)
  const failed: Ref<boolean> = ref(false)
  const failedMessage: Ref<string> = ref('')
  const actionError: Ref<string> = ref('')

  // 列表请求序号：仅最后一次请求可写入数据，过期响应一律丢弃
  let requestSeq = 0

  /** 按当前页码拉取收藏；refresh 失败时保留列表并只置行内提示 */
  async function loadFavorites(keepListOnFailure = false): Promise<void> {
    const seq = ++requestSeq
    try {
      const resp = await listWishlist({ page: page.value, pageSize: PAGE_SIZE })
      if (seq !== requestSeq) return
      items.value = resp.items
      total.value = resp.total
      failed.value = false
      failedMessage.value = ''
      actionError.value = ''
    } catch {
      if (seq !== requestSeq) return
      if (keepListOnFailure) {
        actionError.value = ACTION_FAILED_MESSAGE
        return
      }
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

  /** 清空上一次取消失败提示 */
  function clearActionError(): void {
    actionError.value = ''
  }

  /** 取消收藏：成功后原地刷新当前页，失败保留列表并置不含错误码的提示 */
  async function removeFavorite(programId: string): Promise<void> {
    actionError.value = ''
    try {
      await deleteWishlist(programId)
    } catch {
      actionError.value = ACTION_FAILED_MESSAGE
      return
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
    actionError,
    loadFavorites,
    goToPage,
    retry,
    removeFavorite,
    clearActionError,
  }
}
