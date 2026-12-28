import {ref} from 'vue'
import {defineStore} from 'pinia'

import {listMessages} from '@/api/assistant'
import {runAssistantStream} from '@/api/assistantRun'
import type {
  AssistantChatMessage,
  ChatMessage,
  CustomRunEvent,
  MessagePairItem,
  MessageSegment,
  MessagesResp,
  PersistedRound,
  RunErrorInfo,
  RunEvent,
  RunProgramCard,
  TextMessageContentEvent,
  ToolCallResultEvent,
} from '@/api/types/assistant'
import {BizError} from '@/api/http'
import {useAuthStore} from '@/stores/auth'
import {
  applyTraceEvent,
  normalizeExecutionTrace,
} from '@/views/assistant/composables/executionTrace'

/** 业务码：令牌无效，需要重新登录 */
const CODE_TOKEN_INVALID = 1004
/** 业务码：令牌过期 */
const CODE_TOKEN_EXPIRE = 1005
/** 业务码：服务不可用（网络错误、连接中断等） */
const CODE_UNAVAILABLE = 1006
/** 业务码：同一会话已有进行中的请求 */
const CODE_BUSY = 6001
/** 节目卡自定义事件名 */
const PROGRAM_CARD_EVENT = 'program.card'
/** 记忆类工具名：本轮调用过时收口后刷新偏好 */
const MEMORY_TOOL_NAMES: ReadonlySet<string> = new Set<string>([
  'remember_preference',
  'forget_preference',
])
/** 会话最近一轮缓存键前缀，按 userId 隔离 */
const STORAGE_PREFIX = 'ticketing.assistant.lastRun.'
/** 恢复轮次在消息列表中的固定标识，便于与历史回填去重 */
const RESTORED_USER_ID = 'restored-user'
const RESTORED_ASSISTANT_ID = 'restored-assistant'

/** 判断是否为有效用户标识，与登录态口径保持一致 */
function isValidUserId(value: string | null | undefined): value is string {
  return typeof value === 'string' && value !== '' && value !== '0'
}

/** 判断是否为普通对象 */
function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

/** 归一化单个节目卡，过滤损坏数据 */
function normalizeCard(raw: unknown): RunProgramCard | null {
  if (!isRecord(raw)) return null
  const programId = typeof raw.programId === 'string' ? raw.programId : ''
  if (!programId) return null
  return {
    programId,
    title: typeof raw.title === 'string' ? raw.title : '',
    description: typeof raw.description === 'string' ? raw.description : '',
    city: typeof raw.city === 'string' ? raw.city : '',
    venue: typeof raw.venue === 'string' ? raw.venue : '',
    genres: Array.isArray(raw.genres)
      ? raw.genres.filter((item): item is string => typeof item === 'string')
      : [],
    showTime: typeof raw.showTime === 'string' ? raw.showTime : '',
    minPrice: typeof raw.minPrice === 'string' ? raw.minPrice : '',
    maxPrice: typeof raw.maxPrice === 'string' ? raw.maxPrice : '',
    hasRemain: raw.hasRemain === true,
    imageUrl: typeof raw.imageUrl === 'string' ? raw.imageUrl : '',
    deepLink: typeof raw.deepLink === 'string' ? raw.deepLink : '',
  }
}

/** 归一化消息分段，过滤损坏条目 */
function normalizeSegment(raw: unknown): MessageSegment | null {
  if (!isRecord(raw)) return null
  if (raw.type === 'text' && typeof raw.text === 'string') {
    return {type: 'text', text: raw.text}
  }
  if (raw.type === 'card' && typeof raw.programId === 'string' && raw.programId) {
    return {type: 'card', programId: raw.programId}
  }
  return null
}

/** 从节目卡事件载荷中取出 programId */
function readProgramCardId(value: unknown): string | null {
  if (!isRecord(value)) return null
  return typeof value.programId === 'string' && value.programId ? value.programId : null
}

/** 单轮运行的本地上下文：收口标记与记忆工具调用记录 */
interface RunContext {
  assistantId: string
  token: number
  started: boolean
  terminal: boolean
  memoryToolUsed: boolean
}

/**
 * 助手会话 store：应用级持有消息与运行状态。
 * 视图卸载不清理状态，仅停止、登出与未登录收口会中止当前运行。
 */
export const useAssistantStore = defineStore('assistant', () => {
  const messages = ref<ChatMessage[]>([])
  const running = ref(false)
  const runError = ref<RunErrorInfo | null>(null)
  const stopped = ref(false)
  const hydratedUserId = ref<string | null>(null)
  const preferencesRevision = ref(0)

  // 运行控制句柄与令牌不属于响应式状态，避免视图订阅内部变更
  let activeController: AbortController | null = null
  let runToken = 0
  let messageSeq = 0
  let hydratingPromise: Promise<void> | null = null
  let hydratingUserId: string | null = null

  function nextMessageId(prefix: string): string {
    messageSeq += 1
    return `${prefix}-${Date.now()}-${messageSeq}`
  }

  function storageKey(userId: string): string {
    return `${STORAGE_PREFIX}${userId}`
  }

  function findAssistant(assistantId: string): AssistantChatMessage | null {
    const message = messages.value.find((item) => item.id === assistantId)
    if (!message || message.role !== 'assistant') return null
    return message
  }

  function findLastAssistant(list: ChatMessage[]): AssistantChatMessage | null {
    for (let index = list.length - 1; index >= 0; index -= 1) {
      const message = list[index]
      if (message?.role === 'assistant') return message
    }
    return null
  }

  /** 将最近一轮问答写入 sessionStorage，按用户隔离并只保留渲染必需内容 */
  function persistLastRound(): void {
    const auth = useAuthStore()
    const userId = auth.userId
    if (!isValidUserId(userId)) return
    let assistantIndex = -1
    for (let index = messages.value.length - 1; index >= 0; index -= 1) {
      if (messages.value[index]?.role === 'assistant') {
        assistantIndex = index
        break
      }
    }
    if (assistantIndex === -1) return
    const assistant = messages.value[assistantIndex]
    if (!assistant || assistant.role !== 'assistant') return
    let question = ''
    for (let index = assistantIndex - 1; index >= 0; index -= 1) {
      const candidate = messages.value[index]
      if (candidate?.role === 'user') {
        question = candidate.text
        break
      }
    }
    if (!question) return
    const round: PersistedRound = {
      question,
      segments: assistant.segments,
      cards: assistant.cards,
      executionTrace: assistant.executionTrace,
      stopped: assistant.status !== 'done',
      assistantText: assistant.text,
    }
    try {
      sessionStorage.setItem(storageKey(userId), JSON.stringify(round))
    } catch (error) {
      console.warn('[assistant] 写入会话缓存失败', error)
    }
  }

  /** 读取当前用户最近一轮缓存，缺失或损坏时返回 null */
  function readPersistedRound(userId: string): PersistedRound | null {
    let raw: string | null = null
    try {
      raw = sessionStorage.getItem(storageKey(userId))
    } catch (error) {
      console.warn('[assistant] 读取会话缓存失败', error)
      return null
    }
    if (!raw) return null
    try {
      const parsed: unknown = JSON.parse(raw)
      if (!isRecord(parsed)) return null
      const question = typeof parsed.question === 'string' ? parsed.question : ''
      if (!question) return null
      const segments: MessageSegment[] = []
      if (Array.isArray(parsed.segments)) {
        for (const item of parsed.segments) {
          const segment = normalizeSegment(item)
          if (segment) segments.push(segment)
        }
      }
      const assistantText = typeof parsed.assistantText === 'string' ? parsed.assistantText : ''
      if (segments.length === 0 && assistantText.length === 0) return null
      const cards: RunProgramCard[] = []
      if (Array.isArray(parsed.cards)) {
        for (const item of parsed.cards) {
          const card = normalizeCard(item)
          if (card) cards.push(card)
        }
      }
      const executionTrace = normalizeExecutionTrace(parsed.executionTrace)
      return {
        question,
        segments,
        cards,
        executionTrace,
        stopped: parsed.stopped === true,
        assistantText,
      }
    } catch (error) {
      console.warn('[assistant] 解析会话缓存失败', error)
      return null
    }
  }

  /** 将缓存轮次恢复为已停止或已完成的消息，仅用于刷新后的首次展示 */
  function restoreCachedRound(userId: string): void {
    if (messages.value.length > 0) return
    const round = readPersistedRound(userId)
    if (!round) return
    messages.value.push({id: RESTORED_USER_ID, role: 'user', text: round.question})
    messages.value.push({
      id: RESTORED_ASSISTANT_ID,
      role: 'assistant',
      text: round.assistantText,
      segments: round.segments,
      cards: round.cards,
      executionTrace: round.executionTrace,
      status: round.stopped ? 'stopped' : 'done',
      errorMessage: '',
    })
    stopped.value = round.stopped
  }

  /** 将历史接口返回的问答对映射为对话消息，直接使用服务端重建的分段与卡片快照 */
  function mapHistoryMessages(items: MessagePairItem[]): ChatMessage[] {
    const list: ChatMessage[] = []
    for (const item of items) {
      if (item.question.trim()) {
        list.push({
          id: `history-user-${item.turnId}`,
          role: 'user',
          text: item.question,
        })
      }
      if (item.answer.trim()) {
        list.push({
          id: `history-assistant-${item.turnId}`,
          role: 'assistant',
          text: item.answer,
          segments: item.segments,
          cards: item.programCards,
          executionTrace: normalizeExecutionTrace(item.executionTrace),
          status: 'done',
          errorMessage: '',
        })
      }
    }
    return list
  }

  /** 拉取历史并合并恢复轮次：同一轮只展示一次，未进入历史的缓存轮次予以保留 */
  async function fetchAndMergeHistory(userId: string): Promise<void> {
    let resp: MessagesResp
    try {
      resp = await listMessages()
    } catch (error) {
      console.warn('[assistant] 历史消息加载失败', error)
      return
    }
    if (useAuthStore().userId !== userId) return
    const historyMessages = mapHistoryMessages(resp.messages)
    const restoredAssistant = messages.value.find(
      (item): item is AssistantChatMessage =>
        item.id === RESTORED_ASSISTANT_ID && item.role === 'assistant',
    )
    const restoredUser = messages.value.find((item) => item.id === RESTORED_USER_ID)
    const liveMessages = messages.value.filter(
      (item) => item.id !== RESTORED_USER_ID && item.id !== RESTORED_ASSISTANT_ID,
    )
    const prefix: ChatMessage[] = [...historyMessages]
    if (restoredAssistant) {
      const lastHistoryAssistant = findLastAssistant(historyMessages)
      const inHistory =
        lastHistoryAssistant !== null &&
        lastHistoryAssistant.text.trim() === restoredAssistant.text.trim()
      // 同轮已进入历史时直接丢弃缓存，仅保留未进入历史的恢复轮次
      if (!inHistory && restoredUser && restoredUser.role === 'user') {
        prefix.push(restoredUser, restoredAssistant)
      }
    }
    messages.value = [...prefix, ...liveMessages]
    hydratedUserId.value = userId
  }

  /** 将运行异常映射为面向用户的中文提示，不向用户暴露业务码 */
  function toRunError(error: unknown): RunErrorInfo {
    if (error instanceof BizError) {
      if (error.code === CODE_BUSY) {
        return {
          kind: 'busy',
          message: '对话正在处理中，请稍后重试',
          retryable: true,
          code: error.code,
        }
      }
      if (error.code === CODE_TOKEN_INVALID || error.code === CODE_TOKEN_EXPIRE) {
        return {
          kind: 'auth_required',
          message: '登录已过期，请重新登录',
          retryable: false,
          code: error.code,
        }
      }
      if (error.code === CODE_UNAVAILABLE) {
        return {
          kind: 'network',
          message: '服务暂不可用，请检查网络后重试',
          retryable: true,
          code: error.code,
        }
      }
      const text = error.message.trim()
      return {
        kind: 'run_failed',
        message: text || '回答失败，请稍后重试',
        retryable: true,
        code: error.code,
      }
    }
    return {kind: 'network', message: '服务暂不可用，请稍后重试', retryable: true}
  }

  /** 本轮失败收口：保留已到达文本并展示失败提示与重试入口 */
  function failRound(ctx: RunContext, error: unknown): void {
    if (ctx.terminal) return
    ctx.terminal = true
    const info = toRunError(error)
    runError.value = info
    stopped.value = false
    running.value = false
    if (activeController) activeController = null
    const message = findAssistant(ctx.assistantId)
    if (message) {
      message.status = 'error'
      message.errorMessage = info.message
    }
    persistLastRound()
  }

  /** 正常收口：刷新偏好计数并落缓存 */
  function finishRound(ctx: RunContext): void {
    if (ctx.terminal) return
    ctx.terminal = true
    const message = findAssistant(ctx.assistantId)
    if (message) {
      message.status = 'done'
      message.errorMessage = ''
    }
    running.value = false
    runError.value = null
    stopped.value = false
    activeController = null
    if (ctx.memoryToolUsed) preferencesRevision.value += 1
    persistLastRound()
  }

  /** 追加文本增量：末尾为文本段时合并，否则新起文本段 */
  function appendText(ctx: RunContext, delta: string): void {
    if (!delta) return
    const message = findAssistant(ctx.assistantId)
    if (!message || message.status !== 'streaming') return
    const last = message.segments[message.segments.length - 1]
    if (last && last.type === 'text') {
      last.text += delta
    } else {
      message.segments.push({type: 'text', text: delta})
    }
    message.text += delta
    persistLastRound()
  }

  /** 处理 program.card 自定义事件：在当前位置插入卡片段 */
  function appendCard(ctx: RunContext, event: CustomRunEvent): void {
    if (event.name !== PROGRAM_CARD_EVENT) return
    const programId = readProgramCardId(event.value)
    if (!programId) return
    const message = findAssistant(ctx.assistantId)
    if (!message || message.status !== 'streaming') return
    message.segments.push({type: 'card', programId})
    persistLastRound()
  }

  /** 按事件推进当前助手消息的执行轨迹，全部原文不截断 */
  function appendTrace(ctx: RunContext, event: RunEvent): void {
    const message = findAssistant(ctx.assistantId)
    if (!message || message.status !== 'streaming') return
    const nextTrace = applyTraceEvent(message.executionTrace, event)
    if (nextTrace !== message.executionTrace) message.executionTrace = nextTrace
  }

  /** 处理工具结果：仅检索结果的 programCards 写入当前助手消息，其余工具不动 cards */
  function handleToolResult(ctx: RunContext, event: ToolCallResultEvent): void {
    let payload: unknown
    try {
      payload = JSON.parse(event.content)
    } catch {
      return
    }
    if (!isRecord(payload) || !Array.isArray(payload.programCards)) return
    const message = findAssistant(ctx.assistantId)
    if (!message || message.status !== 'streaming') return
    const cards: RunProgramCard[] = []
    for (const item of payload.programCards) {
      const card = normalizeCard(item)
      if (card) cards.push(card)
    }
    message.cards = cards
  }

  function handleRunError(ctx: RunContext, serverMessage: string): void {
    if (ctx.terminal) return
    ctx.terminal = true
    const text = typeof serverMessage === 'string' ? serverMessage.trim() : ''
    const info: RunErrorInfo = {
      kind: 'run_failed',
      message: text || '回答失败，请稍后重试',
      retryable: true,
    }
    runError.value = info
    stopped.value = false
    running.value = false
    activeController = null
    const message = findAssistant(ctx.assistantId)
    if (message) {
      message.status = 'error'
      message.errorMessage = info.message
    }
    persistLastRound()
  }

  /** 按事件类型推进本轮状态，已失效令牌的事件一律忽略 */
  function handleEvent(event: RunEvent, ctx: RunContext): void {
    if (ctx.token !== runToken) return
    switch (event.type) {
      case 'RUN_STARTED':
        ctx.started = true
        break
      case 'REASONING_CONTENT':
      case 'TOOL_CALL_ARGS':
      case 'TOOL_CALL_END':
        appendTrace(ctx, event)
        break
      case 'TEXT_MESSAGE_CONTENT':
        appendText(ctx, (event as TextMessageContentEvent).delta)
        break
      case 'CUSTOM':
        appendCard(ctx, event)
        break
      case 'TOOL_CALL_START':
        appendTrace(ctx, event)
        if (MEMORY_TOOL_NAMES.has(event.toolCallName)) ctx.memoryToolUsed = true
        break
      case 'TOOL_CALL_RESULT':
        appendTrace(ctx, event)
        handleToolResult(ctx, event)
        break
      case 'RUN_FINISHED':
        finishRound(ctx)
        break
      case 'RUN_ERROR':
        handleRunError(ctx, event.message)
        break
      default:
        break
    }
  }

  /** 执行一轮运行：收到收口帧前断开按失败处理，主动停止静默结束 */
  async function executeRun(
    question: string,
    ctx: RunContext,
    controller: AbortController,
  ): Promise<void> {
    try {
      await runAssistantStream(
        {message: question},
        {onEvent: (event) => handleEvent(event, ctx)},
        controller.signal,
      )
    } catch (error) {
      if (controller.signal.aborted || ctx.token !== runToken) return
      failRound(ctx, error)
      return
    } finally {
      if (activeController === controller) activeController = null
    }
    if (controller.signal.aborted || ctx.token !== runToken) return
    if (!ctx.terminal) {
      failRound(ctx, new BizError(CODE_UNAVAILABLE, '连接中断，请稍后重试'))
    }
  }

  /** 开启本轮助手气泡并启动运行 */
  function startRound(question: string): void {
    const assistant: AssistantChatMessage = {
      id: nextMessageId('assistant'),
      role: 'assistant',
      text: '',
      segments: [],
      cards: [],
      executionTrace: [],
      status: 'streaming',
      errorMessage: '',
    }
    messages.value.push(assistant)
    runError.value = null
    stopped.value = false
    running.value = true
    persistLastRound()
    runToken += 1
    const ctx: RunContext = {
      assistantId: assistant.id,
      token: runToken,
      started: false,
      terminal: false,
      memoryToolUsed: false,
    }
    const controller = new AbortController()
    activeController = controller
    void executeRun(question, ctx, controller)
  }

  /** 发送一轮提问：追加用户消息并启动本轮运行 */
  function send(text: string): void {
    const question = text.trim()
    if (!question || running.value) return
    messages.value.push({id: nextMessageId('user'), role: 'user', text: question})
    startRound(question)
  }

  /** 停止当前运行：中止请求、固化已到达分段并标记已停止 */
  function stop(): void {
    if (!running.value) return
    const controller = activeController
    activeController = null
    controller?.abort()
    // 令牌递增使本轮迟到事件与收口失效
    runToken += 1
    const message = [...messages.value]
      .reverse()
      .find(
        (item): item is AssistantChatMessage =>
          item.role === 'assistant' && item.status === 'streaming',
      )
    if (message) {
      message.status = 'stopped'
      message.errorMessage = ''
    }
    running.value = false
    runError.value = null
    stopped.value = true
    persistLastRound()
  }

  /** 重试最近一轮失败：清理失败气泡并重发最近一条用户消息 */
  function retry(): void {
    if (running.value) return
    const last = messages.value[messages.value.length - 1]
    if (!last || last.role !== 'assistant' || last.status !== 'error') return
    let userIndex = -1
    for (let index = messages.value.length - 2; index >= 0; index -= 1) {
      const candidate = messages.value[index]
      if (candidate?.role === 'user') {
        userIndex = index
        break
      }
    }
    const userMessage = userIndex >= 0 ? messages.value[userIndex] : undefined
    if (!userMessage || userMessage.role !== 'user') return
    messages.value = messages.value.slice(0, userIndex + 1)
    startRound(userMessage.text)
  }

  /**
   * 进入助手页时调用：先恢复最近一轮缓存，再按用户回填一次历史并去重。
   * 同一登录生命周期内重复进入直接复用已有消息，不重复调用历史接口。
   */
  async function hydrate(): Promise<void> {
    const userId = useAuthStore().userId
    if (!isValidUserId(userId) || hydratedUserId.value === userId) return
    if (hydratingPromise && hydratingUserId === userId) {
      await hydratingPromise
      return
    }
    restoreCachedRound(userId)
    const promise = fetchAndMergeHistory(userId)
    hydratingPromise = promise
    hydratingUserId = userId
    try {
      await promise
    } finally {
      if (hydratingPromise === promise) {
        hydratingPromise = null
        hydratingUserId = null
      }
    }
  }

  /** 清理当前助手状态并删除指定用户的会话缓存，供登出与账号切换调用 */
  function reset(clearUserId?: string | null): void {
    const targetUserId = clearUserId ?? useAuthStore().userId
    activeController?.abort()
    activeController = null
    runToken += 1
    messages.value = []
    running.value = false
    runError.value = null
    stopped.value = false
    hydratedUserId.value = null
    preferencesRevision.value = 0
    hydratingPromise = null
    hydratingUserId = null
    if (!isValidUserId(targetUserId)) return
    try {
      sessionStorage.removeItem(storageKey(targetUserId))
    } catch (error) {
      console.warn('[assistant] 删除会话缓存失败', error)
    }
  }

  return {
    messages,
    running,
    runError,
    stopped,
    hydratedUserId,
    preferencesRevision,
    send,
    stop,
    retry,
    hydrate,
    reset,
  }
})
