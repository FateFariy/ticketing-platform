import { ref } from 'vue'

import { listConversations } from '@/api/assistant'
import { formatRelativeTime } from '@/utils/format'

import type { ConversationView } from '../types.ts'

/** 会话列表数据：按最近活跃倒序展示标题与相对时间，不展示消息条数 */
export function useConversations() {
  const conversations = ref<ConversationView[]>([])
  const loading = ref(false)
  const failed = ref(false)

  async function load(): Promise<void> {
    loading.value = true
    failed.value = false
    try {
      const resp = await listConversations()
      const sorted = [...resp.conversations].sort((a, b) =>
        b.lastMessageAt.localeCompare(a.lastMessageAt),
      )
      conversations.value = sorted.map((item) => ({
        id: item.conversationId,
        title: item.title,
        meta: formatRelativeTime(item.lastMessageAt, Date.now(), 'conversation'),
      }))
    } catch {
      conversations.value = []
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  return { conversations, loading, failed, load }
}
