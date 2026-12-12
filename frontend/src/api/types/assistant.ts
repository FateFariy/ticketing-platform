/** 发起一轮对话请求 */
export interface RunReq {
  /** 缺省表示新开会话 */
  conversationId?: string
  message: string
}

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

/** 轮次列表响应 */
export interface MessagesResp {
  messages: MessagePairItem[]
}

/** 用户偏好条目 */
export interface PreferenceItem {
  preferenceId: string
  slot: string
  value: string
  polarity: string
}

/** 偏好列表响应 */
export interface PreferencesResp {
  preferences: PreferenceItem[]
}

/** 删除偏好响应，deleted 为实际删除行数，0 表示目标已不存在 */
export interface DeletePreferenceResp {
  deleted: number
}
