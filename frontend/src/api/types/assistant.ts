/** 轮次快照响应，finishedAt 未结束为空字符串 */
export interface RunResp {
  runId: string
  status: string
  finalText: string
  finishedAt: string
}

/** 会话中的一轮问答，answer 为空表示本轮未成功收口 */
export interface MessagePairItem {
  /** 轮次标识 */
  turnId: string
  /** 用户提问文本 */
  question: string
  /** 剥离卡标记后的干净回答文本 */
  answer: string
  /** 轮次创建时间 */
  createdAt: string
  /** 当轮节目卡快照数组，无检索结果时为空数组 */
  programCards: RunProgramCard[]
  /** 按插入位置由干净文本与卡片段交错重建的分段序列 */
  segments: MessageSegment[]
  /** 当轮执行轨迹，按思考与工具调用发生顺序混排，无轨迹时为空数组 */
  executionTrace: ExecutionTraceItem[]
}

/** 会话轮次列表查询；会话由服务端按身份上下文解析，无路径参数 */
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

/** 精简运行入参：仅携带本轮用户提问文本，会话与运行标识由服务端生成 */
export interface RunInput {
  message: string
}

/** 轮次开始事件，携带服务端下发的会话标识与运行标识 */
export interface RunStartedEvent {
  type: 'RUN_STARTED'
  conversationId: string
  runId: string
}

/** 模型思考增量事件，仅携带增量文本 */
export interface ReasoningContentEvent {
  type: 'REASONING_CONTENT'
  delta: string
}

/** 文本消息开始事件 */
export interface TextMessageStartEvent {
  type: 'TEXT_MESSAGE_START'
  messageId: string
}

/** 文本增量事件 */
export interface TextMessageContentEvent {
  type: 'TEXT_MESSAGE_CONTENT'
  messageId: string
  delta: string
}

/** 文本消息结束事件 */
export interface TextMessageEndEvent {
  type: 'TEXT_MESSAGE_END'
  messageId: string
}

/** 工具调用开始事件 */
export interface ToolCallStartEvent {
  type: 'TOOL_CALL_START'
  toolCallId: string
  toolCallName: string
}

/** 工具入参增量事件 */
export interface ToolCallArgsEvent {
  type: 'TOOL_CALL_ARGS'
  toolCallId: string
  delta: string
}

/** 工具调用结束事件 */
export interface ToolCallEndEvent {
  type: 'TOOL_CALL_END'
  toolCallId: string
}

/** 工具结果事件，content 为结构化载荷的 JSON 字符串 */
export interface ToolCallResultEvent {
  type: 'TOOL_CALL_RESULT'
  toolCallId: string
  content: string
}

/** 自定义事件，program.card 的 name 固定为 program.card */
export interface CustomRunEvent {
  type: 'CUSTOM'
  name: string
  value: unknown
}

/** 模型限流重试事件，attempt 为重试序号 */
export interface ModelRetryEvent {
  type: 'MODEL_RETRY'
  attempt: number
}

/** 轮次正常收口事件 */
export interface RunFinishedEvent {
  type: 'RUN_FINISHED'
}

/** 轮次异常收口事件，message 为服务端错误提示 */
export interface RunErrorEvent {
  type: 'RUN_ERROR'
  message: string
}

/** 运行事件联合：按 type 判别，未列出的类型在解析层直接跳过 */
export type RunEvent =
  | RunStartedEvent
  | ReasoningContentEvent
  | TextMessageStartEvent
  | TextMessageContentEvent
  | TextMessageEndEvent
  | ToolCallStartEvent
  | ToolCallArgsEvent
  | ToolCallEndEvent
  | ToolCallResultEvent
  | CustomRunEvent
  | ModelRetryEvent
  | RunFinishedEvent
  | RunErrorEvent

/** 节目卡事件载荷：programId 为十进制字符串 */
export interface ProgramCardEventValue {
  programId: string
}

/** 节目卡条目：事件卡渲染所需字段，价格直接使用十进制字符串 */
export interface RunProgramCard {
  programId: string
  title: string
  description: string
  city: string
  venue: string
  genres: string[]
  showTime: string
  minPrice: string
  maxPrice: string
  hasRemain: boolean
  imageUrl: string
  deepLink: string
}

/** 助手消息分段：文本段与节目卡片段按到达顺序排列 */
export type MessageSegment = { type: 'text'; text: string } | { type: 'card'; programId: string }

/** 助手消息状态：流式接收中、已收口、用户停止、运行失败 */
export type AssistantMessageStatus = 'streaming' | 'done' | 'stopped' | 'error'

/** 用户消息 */
export interface UserChatMessage {
  id: string
  role: 'user'
  text: string
}

/** 执行轨迹条目：思考文本与工具调用按发生顺序混排，全部保存原文 */
export type ExecutionTraceItem =
  | { kind: 'reasoning'; text: string }
  | {
  kind: 'tool'
  toolCallId: string
  toolName: string
  args: string
  result: string
  status: 'running' | 'done'
}

/** 助手消息：携带分段、节目卡、执行轨迹与轮次状态，text 为文本段拼接结果 */
export interface AssistantChatMessage {
  id: string
  role: 'assistant'
  text: string
  segments: MessageSegment[]
  cards: RunProgramCard[]
  executionTrace: ExecutionTraceItem[]
  status: AssistantMessageStatus
  errorMessage: string
}

/** 对话消息联合 */
export type ChatMessage = UserChatMessage | AssistantChatMessage

/** 运行错误分类：决定重试与提示方式 */
export type RunErrorKind = 'busy' | 'auth_required' | 'network' | 'run_failed' | 'stopped'

/** 运行错误提示：message 为面向用户的提示，code 仅供内部判断不展示 */
export interface RunErrorInfo {
  kind: RunErrorKind
  message: string
  retryable: boolean
  code?: number
}

/** 最近一轮缓存：刷新恢复与历史回填去重所需的持久化结构 */
export interface PersistedRound {
  question: string
  segments: MessageSegment[]
  cards: RunProgramCard[]
  executionTrace: ExecutionTraceItem[]
  stopped: boolean
  assistantText: string
}
