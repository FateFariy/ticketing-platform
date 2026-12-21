/** 轮次快照响应，finishedAt 未结束为空字符串 */
export interface RunResp {
  runId: string
  conversationId: string
  status: string
  finalText: string
  finishedAt: string
}

/** 会话中的一轮问答，answer 为空表示本轮未成功收口 */
export interface MessagePairItem {
  turnId: string
  question: string
  answer: string
  createdAt: string
}

/** 会话轮次列表查询；conversationId 由路径参数传入 */
export interface MessagesReq {
  limit?: number
}

/** 轮次列表响应 */
export interface MessagesResp {
  messages: MessagePairItem[]
}

/** 用户偏好条目；updated_at 按后端契约保留下划线 key */
export interface PreferenceItem {
  preferenceId: string
  slot: string
  value: string
  polarity: string
  schema: string
  content: string
  updated_at: string
}

/** 偏好列表查询，limit 缺省由后端取默认值 */
export interface PreferencesReq {
  limit?: number
}

/** 偏好列表响应 */
export interface PreferencesResp {
  preferences: PreferenceItem[]
}

/** 批量删除偏好请求，单条即传一个 ID，最多 50 条 */
export interface DeletePreferencesReq {
  preferenceIds: string[]
}

/** 偏好删除响应，deleted 为实际删除行数，0 表示目标均已不存在 */
export interface DeletePreferencesResp {
  deleted: number
}

/** 会话列表条目，标题与最近活跃时间均由服务端生成 */
export interface ConversationItem {
  conversationId: string
  title: string
  lastMessageAt: string
}

/** 会话列表查询，limit 缺省由后端取默认值 */
export interface ConversationsReq {
  limit?: number
}

/** 会话列表响应，无数据时返回空数组 */
export interface ConversationsResp {
  conversations: ConversationItem[]
}
