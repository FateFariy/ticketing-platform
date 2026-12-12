import { ref } from 'vue'
import { defineStore } from 'pinia'

import { NATIONWIDE } from '@/constants/cities'

export { NATIONWIDE } from '@/constants/cities'

/** 当前城市持久化键 */
const STORAGE_KEY = 'ticketing.city'

/** 读取持久化城市，缺失、非字符串或解析失败均按未选择处理 */
function readPersistedCity(): string {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) {
    return NATIONWIDE
  }
  try {
    const parsed = JSON.parse(raw) as unknown
    return typeof parsed === 'string' ? parsed : NATIONWIDE
  } catch {
    return NATIONWIDE
  }
}

/** 城市选择 store：在 store 定义阶段回填持久化城市，此后只由 action 维护 */
export const useCityStore = defineStore('city', () => {
  const city = ref<string>(readPersistedCity())

  /** 选择城市并持久化 */
  function selectCity(next: string): void {
    city.value = next
    localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
  }

  return { city, selectCity }
})
