/** 会话列表视图模型：标题与相对时间 */
export interface ConversationView {
  id: string
  title: string
  meta: string
}

/** 偏好视图模型：面向展示的自然语言字段 */
export interface PreferenceView {
  id: string
  dimension: string
  polarity: 'prefer' | 'avoid'
  value: string
  quote: string
  time: string
}
