import type {RunEvent, RunInput} from '@/api/types/assistant'

import {BizError, SERVICE_BASE, silentRefresh} from '@/api/http'
import {useAuthStore} from '@/stores/auth'
import {open as openLoginModal} from '@/stores/loginModal'

/** 业务码：令牌无效，需要重新登录 */
const CODE_TOKEN_INVALID = 1004
/** 业务码：令牌过期，可凭 refresh token 静默续期 */
const CODE_TOKEN_EXPIRE = 1005
/** 业务码：服务不可用，网络错误、超时与连接中断统一映射到此码 */
const CODE_UNAVAILABLE = 1006
/** 业务码：同一会话已有进行中的请求 */
const CODE_BUSY = 6001
/** 会话忙时的自动重试延迟 */
const BUSY_RETRY_DELAY_MS = 500

/** 运行事件流回调 */
export interface AssistantRunHandlers {
  onEvent: (event: RunEvent) => void
}

/** 后端下发的事件类型集合，未知类型直接跳过 */
const KNOWN_EVENT_TYPES: ReadonlySet<string> = new Set<string>([
  'RUN_STARTED',
  'REASONING_CONTENT',
  'TEXT_MESSAGE_START',
  'TEXT_MESSAGE_CONTENT',
  'TEXT_MESSAGE_END',
  'TOOL_CALL_START',
  'TOOL_CALL_ARGS',
  'TOOL_CALL_END',
  'TOOL_CALL_RESULT',
  'CUSTOM',
  'MODEL_RETRY',
  'RUN_FINISHED',
  'RUN_ERROR',
])

/** 统一响应信封，仅解析业务码与消息 */
interface ResponseEnvelope {
  code: number
  msg: string
}

/** 判断异常是否由中止请求触发 */
function isAbortError(error: unknown): boolean {
  return error instanceof Error && error.name === 'AbortError'
}

/** 判断响应是否 JSON 信封结构 */
function parseEnvelope(payload: unknown): ResponseEnvelope | null {
  if (typeof payload !== 'object' || payload === null) return null
  const record = payload as Record<string, unknown>
  if (typeof record.code !== 'number') return null
  return {
    code: record.code,
    msg: typeof record.msg === 'string' ? record.msg : '',
  }
}

/** 延迟指定毫秒，期间收到中止信号立即结束等待 */
function delay(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve()
      return
    }
    const timer = globalThis.setTimeout(() => {
      signal.removeEventListener('abort', handleAbort)
      resolve()
    }, ms)

    function handleAbort(): void {
      globalThis.clearTimeout(timer)
      resolve()
    }

    signal.addEventListener('abort', handleAbort, {once: true})
  })
}

/** 拼装运行接口地址，沿用 axios 实例的接口基址 */
function runsUrl(): string {
  const base = import.meta.env.VITE_API_BASE ?? ''
  return `${base.replace(/\/$/, '')}${SERVICE_BASE.assistant}/runs`
}

/** 读取 JSON 响应体的统一信封，非法响应返回 null */
async function readEnvelope(response: Response): Promise<ResponseEnvelope | null> {
  try {
    const payload: unknown = await response.json()
    return parseEnvelope(payload)
  } catch {
    return null
  }
}

/**
 * 消费 SSE 响应流：按行缓冲，空行切帧，跳过注释行（含 : ping），
 * 多行 data 以换行拼接后解析为事件，未知类型与单帧解析失败直接跳过。
 */
async function consumeEventStream(
  response: Response,
  handlers: AssistantRunHandlers,
  signal: AbortSignal,
): Promise<void> {
  const body = response.body
  if (!body) {
    throw new BizError(CODE_UNAVAILABLE, '服务暂不可用')
  }
  const reader = body.getReader()
  const decoder = new TextDecoder('utf-8')
  const dataLines: string[] = []
  let buffer = ''

  function dispatch(): void {
    if (dataLines.length === 0) return
    const payload = dataLines.join('\n')
    dataLines.length = 0
    let parsed: unknown
    try {
      parsed = JSON.parse(payload)
    } catch {
      console.warn('[assistant] 事件帧解析失败，已跳过')
      return
    }
    if (typeof parsed !== 'object' || parsed === null) return
    const type = (parsed as { type?: unknown }).type
    if (typeof type !== 'string' || !KNOWN_EVENT_TYPES.has(type)) return
    handlers.onEvent(parsed as RunEvent)
  }

  function handleLine(rawLine: string): void {
    const line = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine
    if (line === '') {
      dispatch()
      return
    }
    // 以冒号开头的是注释行，包含 15s 心跳 : ping
    if (line.startsWith(':')) return
    if (line.startsWith('data:')) {
      const value = line.slice(5)
      dataLines.push(value.startsWith(' ') ? value.slice(1) : value)
    }
  }

  try {
    for (; ;) {
      const {done, value} = await reader.read()
      if (done) break
      buffer += decoder.decode(value, {stream: true})
      let lineEnd = buffer.indexOf('\n')
      while (lineEnd !== -1) {
        handleLine(buffer.slice(0, lineEnd))
        buffer = buffer.slice(lineEnd + 1)
        lineEnd = buffer.indexOf('\n')
      }
    }
    buffer += decoder.decode()
    if (buffer.length > 0) handleLine(buffer)
    dispatch()
  } catch (error) {
    if (signal.aborted || isAbortError(error)) return
    throw new BizError(CODE_UNAVAILABLE, '连接中断，请稍后重试')
  } finally {
    reader.releaseLock()
  }
}

/**
 * 发起一轮对话运行并按事件回调推送结果。
 * 流前业务码在此统一处理：1005 静默续期后重试一次，1004 唤起登录弹窗并中止，
 * 6001 延迟约 500ms 重试一次；用户中止请求时静默返回。
 */
export async function runAssistantStream(
  input: RunInput,
  handlers: AssistantRunHandlers,
  signal: AbortSignal,
): Promise<void> {
  const url = runsUrl()
  let refreshed = false
  let busyRetried = false

  for (; ;) {
    if (signal.aborted) return
    const auth = useAuthStore()
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
    }
    if (auth.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`
    }

    let response: Response
    try {
      response = await fetch(url, {
        method: 'POST',
        headers,
        body: JSON.stringify(input),
        signal,
      })
    } catch (error) {
      if (signal.aborted || isAbortError(error)) return
      throw new BizError(CODE_UNAVAILABLE, '服务暂不可用')
    }

    const contentType = response.headers.get('content-type') ?? ''
    if (response.ok && contentType.includes('text/event-stream')) {
      await consumeEventStream(response, handlers, signal)
      return
    }

    const envelope = await readEnvelope(response)
    if (!envelope) {
      throw new BizError(CODE_UNAVAILABLE, '服务暂不可用')
    }
    if (!response.ok) {
      throw new BizError(CODE_UNAVAILABLE, '服务暂不可用')
    }

    if (envelope.code === CODE_TOKEN_EXPIRE && !refreshed) {
      refreshed = true
      try {
        await silentRefresh()
      } catch {
        useAuthStore().logout()
        openLoginModal()
        throw new BizError(CODE_TOKEN_EXPIRE, '登录已过期')
      }
      continue
    }
    if (envelope.code === CODE_TOKEN_INVALID) {
      useAuthStore().logout()
      openLoginModal()
      throw new BizError(CODE_TOKEN_INVALID, '登录已过期，请重新登录')
    }
    if (envelope.code === CODE_BUSY && !busyRetried) {
      busyRetried = true
      await delay(BUSY_RETRY_DELAY_MS, signal)
      continue
    }
    throw new BizError(envelope.code, envelope.msg)
  }
}
