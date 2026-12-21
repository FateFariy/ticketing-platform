import { computed, ref } from 'vue'

import { clearPreferences, deletePreferences, listPreferences } from '@/api/assistant'
import { formatRelativeTime } from '@/utils/format'

import type { PreferenceView } from '../types.ts'

const DIMENSION_LABELS: Record<string, string> = {
  genre: '类型',
  venue: '场馆',
  artist: '艺人',
}

function resolveSchema(schema: string, slot: string): string {
  if (DIMENSION_LABELS[schema]) return schema
  if (slot.startsWith('genre')) return 'genre'
  if (slot.startsWith('venue')) return 'venue'
  if (slot.startsWith('artist')) return 'artist'
  return ''
}

/** 偏好数据：把服务端槽位契约映射为可展示的自然语言视图模型 */
export function usePreferences() {
  const preferences = ref<PreferenceView[]>([])
  const loading = ref(false)
  const failed = ref(false)
  const count = computed(() => preferences.value.length)

  async function load(): Promise<void> {
    loading.value = true
    failed.value = false
    try {
      const resp = await listPreferences()
      const sorted = [...resp.preferences].sort((a, b) => b.updated_at.localeCompare(a.updated_at))
      preferences.value = sorted.map((item) => {
        const schema = resolveSchema(item.schema, item.slot)
        return {
          id: item.preferenceId,
          dimension: DIMENSION_LABELS[schema] ?? '偏好',
          polarity: item.polarity === 'avoid' ? 'avoid' : 'prefer',
          value: item.value,
          quote: item.content || item.value,
          time: formatRelativeTime(item.updated_at, Date.now()),
        }
      })
    } catch {
      preferences.value = []
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  async function removeMany(ids: string[]): Promise<boolean> {
    if (!ids.length) return false
    try {
      await deletePreferences({ preferenceIds: ids })
      const removed = new Set(ids)
      preferences.value = preferences.value.filter((item) => !removed.has(item.id))
      return true
    } catch {
      return false
    }
  }

  async function clearAll(): Promise<boolean> {
    try {
      await clearPreferences()
      preferences.value = []
      return true
    } catch {
      return false
    }
  }

  return { preferences, loading, failed, count, load, removeMany, clearAll }
}
