import { del, get, post } from '@/api/http'
import type {
  DeletePreferenceResp,
  MessagesResp,
  PreferencesResp,
  RunResp,
} from '@/api/types/assistant'

/** 查询单轮对话快照；本轮对话的流式推送不在此实现 */
export function getRun(runId: string): Promise<RunResp> {
  return get<RunResp>(`/runs/${runId}`)
}

/** 取消单轮对话 */
export function cancelRun(runId: string): Promise<void> {
  return post<void>(`/runs/${runId}/cancel`)
}

/** 查询会话的问答轮次列表，limit 按问答对轮数计 */
export function listMessages(conversationId: string, limit?: number): Promise<MessagesResp> {
  return get<MessagesResp>(`/conversations/${conversationId}/messages`, { params: { limit } })
}

/** 查询当前用户的偏好列表，limit 缺省由后端取默认值 */
export function listPreferences(limit?: number): Promise<PreferencesResp> {
  return get<PreferencesResp>('/preferences', { params: { limit } })
}

/** 按 ID 删除单条偏好，deleted 为实际删除行数 */
export function deletePreference(preferenceId: string): Promise<DeletePreferenceResp> {
  return del<DeletePreferenceResp>(`/preferences/${preferenceId}`)
}
