import type {ExecutionTraceItem, RunEvent} from '../../../api/types/assistant'

type ToolTraceItem = Extract<ExecutionTraceItem, { kind: 'tool' }>

/** 按 toolCallId 查找工具条目下标，未命中返回 -1 */
function findToolIndex(trace: ExecutionTraceItem[], toolCallId: string): number {
  return trace.findIndex((item) => item.kind === 'tool' && item.toolCallId === toolCallId)
}

/** 纯函数替换指定下标的工具条目，保持输入数组不变 */
function replaceTool(
  trace: ExecutionTraceItem[],
  index: number,
  updater: (item: ToolTraceItem) => ToolTraceItem,
): ExecutionTraceItem[] {
  if (index < 0) return trace
  const current = trace[index]
  if (!current || current.kind !== 'tool') return trace
  const updated = updater(current)
  if (updated === current) return trace
  const next = trace.slice()
  next[index] = updated
  return next
}

/**
 * 按事件顺序推进执行轨迹：连续思考增量合并，工具帧按 toolCallId 关联，
 * 结果与开始/结束帧不要求相邻，全部原文不截断。返回新数组，不修改入参。
 */
export function applyTraceEvent(
  trace: ExecutionTraceItem[],
  event: RunEvent,
): ExecutionTraceItem[] {
  switch (event.type) {
    case 'REASONING_CONTENT': {
      if (!event.delta) return trace
      const lastIndex = trace.length - 1
      const last = trace[lastIndex]
      if (last && last.kind === 'reasoning') {
        const next = trace.slice()
        next[lastIndex] = {kind: 'reasoning', text: last.text + event.delta}
        return next
      }
      return [...trace, {kind: 'reasoning', text: event.delta}]
    }
    case 'TOOL_CALL_START': {
      if (findToolIndex(trace, event.toolCallId) !== -1) return trace
      return [
        ...trace,
        {
          kind: 'tool',
          toolCallId: event.toolCallId,
          toolName: event.toolCallName,
          args: '',
          result: '',
          status: 'running',
        },
      ]
    }
    case 'TOOL_CALL_ARGS': {
      if (!event.delta) return trace
      return replaceTool(trace, findToolIndex(trace, event.toolCallId), (item) => ({
        ...item,
        args: item.args + event.delta,
      }))
    }
    case 'TOOL_CALL_END':
      return replaceTool(trace, findToolIndex(trace, event.toolCallId), (item) =>
        item.status === 'done' ? item : {...item, status: 'done'},
      )
    case 'TOOL_CALL_RESULT':
      return replaceTool(trace, findToolIndex(trace, event.toolCallId), (item) =>
        item.result === event.content ? item : {...item, result: event.content},
      )
    default:
      return trace
  }
}

/** 归一化来自历史接口或本地缓存的轨迹数组，过滤损坏条目，缺省返回空数组 */
export function normalizeExecutionTrace(raw: unknown): ExecutionTraceItem[] {
  if (!Array.isArray(raw)) return []
  const result: ExecutionTraceItem[] = []
  for (const entry of raw) {
    if (!entry || typeof entry !== 'object') continue
    const record = entry as Record<string, unknown>
    if (record.kind === 'reasoning') {
      if (typeof record.text === 'string' && record.text.length > 0) {
        result.push({kind: 'reasoning', text: record.text})
      }
      continue
    }
    if (
      record.kind === 'tool' &&
      typeof record.toolCallId === 'string' &&
      record.toolCallId.length > 0 &&
      typeof record.toolName === 'string' &&
      typeof record.args === 'string' &&
      typeof record.result === 'string' &&
      (record.status === 'running' || record.status === 'done')
    ) {
      result.push({
        kind: 'tool',
        toolCallId: record.toolCallId,
        toolName: record.toolName,
        args: record.args,
        result: record.result,
        status: record.status,
      })
    }
  }
  return result
}
