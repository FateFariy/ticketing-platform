import assert from 'node:assert/strict'
import test from 'node:test'

import type {ExecutionTraceItem, RunEvent} from '../../../api/types/assistant'
import {applyTraceEvent} from '../executionTrace.ts'

function reduce(events: RunEvent[]): ExecutionTraceItem[] {
  return events.reduce(applyTraceEvent, [] as ExecutionTraceItem[])
}

test('连续思考增量合并到末尾 reasoning 条目', () => {
  const trace = reduce([
    {type: 'REASONING_CONTENT', delta: '先查'},
    {type: 'REASONING_CONTENT', delta: '上海的话剧'},
    {type: 'TEXT_MESSAGE_CONTENT', messageId: 'm1', delta: '回答正文'},
    {type: 'REASONING_CONTENT', delta: '，再筛选预算'},
    {type: 'REASONING_CONTENT', delta: ''},
  ])
  assert.deepEqual(trace, [{kind: 'reasoning', text: '先查上海的话剧，再筛选预算'}])
})

test('工具参数按 toolCallId 累加原文', () => {
  const trace = reduce([
    {type: 'TOOL_CALL_START', toolCallId: 'call-1', toolCallName: 'search_programs'},
    {type: 'TOOL_CALL_ARGS', toolCallId: 'call-1', delta: '{"city":"上海",'},
    {type: 'TOOL_CALL_ARGS', toolCallId: 'call-1', delta: '"genre":"话剧"}'},
  ])
  assert.deepEqual(trace, [
    {
      kind: 'tool',
      toolCallId: 'call-1',
      toolName: 'search_programs',
      args: '{"city":"上海","genre":"话剧"}',
      result: '',
      status: 'running',
    },
  ])
})

test('多工具并发结果帧在所有 END 之后按 toolCallId 关联', () => {
  const trace = reduce([
    {type: 'TOOL_CALL_START', toolCallId: 'c1', toolCallName: 'search_programs'},
    {type: 'TOOL_CALL_ARGS', toolCallId: 'c1', delta: '{"city":"上海"}'},
    {type: 'TOOL_CALL_START', toolCallId: 'c2', toolCallName: 'get_program_detail'},
    {type: 'TOOL_CALL_ARGS', toolCallId: 'c2', delta: '{"programId":"42"}'},
    {type: 'TOOL_CALL_END', toolCallId: 'c2'},
    {type: 'TOOL_CALL_END', toolCallId: 'c1'},
    {type: 'TOOL_CALL_RESULT', toolCallId: 'c2', content: '{"title":"剧目B"}'},
    {type: 'TOOL_CALL_RESULT', toolCallId: 'c1', content: '{"programCards":[]}'},
  ])
  assert.deepEqual(trace, [
    {
      kind: 'tool',
      toolCallId: 'c1',
      toolName: 'search_programs',
      args: '{"city":"上海"}',
      result: '{"programCards":[]}',
      status: 'done',
    },
    {
      kind: 'tool',
      toolCallId: 'c2',
      toolName: 'get_program_detail',
      args: '{"programId":"42"}',
      result: '{"title":"剧目B"}',
      status: 'done',
    },
  ])
})

test('思考与工具交错按到达顺序混排', () => {
  const trace = reduce([
    {type: 'REASONING_CONTENT', delta: '先检索'},
    {type: 'TOOL_CALL_START', toolCallId: 'c1', toolCallName: 'search_programs'},
    {type: 'TOOL_CALL_ARGS', toolCallId: 'c1', delta: '{"q":"话剧"}'},
    {type: 'TOOL_CALL_END', toolCallId: 'c1'},
    {type: 'TOOL_CALL_RESULT', toolCallId: 'c1', content: '{"programCards":[]}'},
    {type: 'REASONING_CONTENT', delta: '再看详情'},
    {type: 'TOOL_CALL_START', toolCallId: 'c2', toolCallName: 'get_program_detail'},
    {type: 'TOOL_CALL_END', toolCallId: 'c2'},
    {type: 'REASONING_CONTENT', delta: '整理回答'},
  ])
  assert.deepEqual(trace, [
    {kind: 'reasoning', text: '先检索'},
    {
      kind: 'tool',
      toolCallId: 'c1',
      toolName: 'search_programs',
      args: '{"q":"话剧"}',
      result: '{"programCards":[]}',
      status: 'done',
    },
    {kind: 'reasoning', text: '再看详情'},
    {
      kind: 'tool',
      toolCallId: 'c2',
      toolName: 'get_program_detail',
      args: '',
      result: '',
      status: 'done',
    },
    {kind: 'reasoning', text: '整理回答'},
  ])
})

test('思考与工具原文不截断且 reducer 不修改入参', () => {
  const longThought = '<script>alert(1)</script>\n' + '思'.repeat(4000)
  const longArgs = '{"text":"' + '参'.repeat(4000) + '"}'
  const longResult = '{"content":"' + '结'.repeat(4000) + '"}'
  const trace = reduce([
    {type: 'REASONING_CONTENT', delta: '前'.repeat(4000)},
    {type: 'REASONING_CONTENT', delta: longThought},
    {type: 'TOOL_CALL_START', toolCallId: 'big', toolCallName: 'search_programs'},
    {type: 'TOOL_CALL_ARGS', toolCallId: 'big', delta: longArgs},
    {type: 'TOOL_CALL_END', toolCallId: 'big'},
    {type: 'TOOL_CALL_RESULT', toolCallId: 'big', content: longResult},
  ])
  assert.deepEqual(trace, [
    {kind: 'reasoning', text: '前'.repeat(4000) + longThought},
    {
      kind: 'tool',
      toolCallId: 'big',
      toolName: 'search_programs',
      args: longArgs,
      result: longResult,
      status: 'done',
    },
  ])

  const previous: ExecutionTraceItem[] = [{kind: 'reasoning', text: '旧'}]
  const updated = applyTraceEvent(previous, {type: 'REASONING_CONTENT', delta: '新'})
  assert.deepEqual(previous, [{kind: 'reasoning', text: '旧'}])
  assert.deepEqual(updated, [{kind: 'reasoning', text: '旧新'}])
})
