import { computed, ref } from 'vue'
import { defineStore } from 'pinia'

/**
 * 全局应用状态 store。
 * 当前只提供请求计数骨架，供请求层后续接入 loading 展示。
 */
export const useAppStore = defineStore('app', () => {
  const loadingCount = ref(0)

  /** 是否有请求进行中 */
  const loading = computed(() => loadingCount.value > 0)

  /** 开始一个请求，计数加一 */
  function startLoading(): void {
    loadingCount.value += 1
  }

  /** 结束一个请求，计数减一且不小于 0 */
  function stopLoading(): void {
    loadingCount.value = Math.max(loadingCount.value - 1, 0)
  }

  return { loadingCount, loading, startLoading, stopLoading }
})
