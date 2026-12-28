import {del, get, SERVICE_BASE} from '@/api/http'
import type {
  DeletePreferencesReq,
  DeletePreferencesResp,
  MessagesReq,
  MessagesResp,
  PreferencesReq,
  PreferencesResp,
  RunResp,
} from '@/api/types/assistant'

/** 查询单轮对话快照；本轮对话的流式推送不在此实现 */
export function getRun(runId: string): Promise<RunResp> {
  return get<RunResp>(`${SERVICE_BASE.assistant}/runs/${runId}`)
}

/** 查询当前用户会话的问答轮次列表，limit 按问答对轮数计 */
export function listMessages(req: MessagesReq = {}): Promise<MessagesResp> {
  return get<MessagesResp>(`${SERVICE_BASE.assistant}/conversation/messages`, {params: req})
}

/** 查询当前用户的偏好列表，limit 缺省由后端取默认值 */
export function listPreferences(req: PreferencesReq = {}): Promise<PreferencesResp> {
  return get<PreferencesResp>(`${SERVICE_BASE.assistant}/preferences`, {params: req})
}

/** 按 ID 批量删除偏好，单条即传一个 ID，deleted 为实际删除行数 */
export function deletePreferences(req: DeletePreferencesReq): Promise<DeletePreferencesResp> {
  return del<DeletePreferencesResp>(`${SERVICE_BASE.assistant}/preferences/batch`, req)
}

/** 清空当前用户全部偏好，deleted 为实际删除行数 */
export function clearPreferences(): Promise<DeletePreferencesResp> {
  return del<DeletePreferencesResp>(`${SERVICE_BASE.assistant}/preferences`)
}
