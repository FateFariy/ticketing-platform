<script lang="ts" setup>
import {computed, ref, useId, watch} from 'vue'

import type {AssistantMessageStatus, ExecutionTraceItem} from '@/api/types/assistant'

/**
 * 整块自绘的原因：el-collapse 经主题变量与插槽无法表达「状态摘要 + 步骤时间线」的层级与连线布局，
 * 按 docs/conventions.md 2.6 的例外条款改用原生按钮与列表语义实现，保留 aria-expanded 与键盘可达性。
 */

/** 后端工具名到中文动作名的固定映射，未列出的工具回退为原始工具名 */
const TOOL_ACTIONS: Record<string, string> = {
  search_programs: '检索节目',
  get_program_detail: '查看节目详情',
  remember_preference: '记住偏好',
  forget_preference: '遗忘偏好',
}

const props = defineProps<{
  trace: ExecutionTraceItem[]
  status: AssistantMessageStatus
}>()

const baseId = useId()
const panelBodyId = `${baseId}-trace-body`

const panelOpen = ref(props.status === 'streaming')
const expandedTools = ref<string[]>([])
let manuallyToggled = false

const toolCount = computed(() => props.trace.filter((item) => item.kind === 'tool').length)
const streaming = computed(() => props.status === 'streaming')

/** 运行中显示「执行中…」，收口后显示固定标题与工具调用次数 */
const blockTitle = computed(() => {
  if (streaming.value) return '执行中…'
  return toolCount.value > 0 ? `已处理 · ${toolCount.value} 次工具调用` : '已处理'
})

function toolAction(toolName: string): string {
  return TOOL_ACTIONS[toolName] ?? toolName
}

function toolBodyId(toolCallId: string): string {
  return `${baseId}-tool-${toolCallId}`
}

function isToolExpanded(toolCallId: string): boolean {
  return expandedTools.value.includes(toolCallId)
}

function toggleTool(toolCallId: string): void {
  expandedTools.value = isToolExpanded(toolCallId)
    ? expandedTools.value.filter((item) => item !== toolCallId)
    : [...expandedTools.value, toolCallId]
}

/** 手动切换后本次运行不再自动收起，尊重用户操作 */
function togglePanel(): void {
  manuallyToggled = true
  panelOpen.value = !panelOpen.value
}

// 只在首次由运行态进入收口态且用户未手动切换过折叠时默认收起
watch(
  () => props.status,
  (status, previous) => {
    if (previous === 'streaming' && status !== 'streaming' && !manuallyToggled) {
      panelOpen.value = false
    }
  },
)
</script>

<template>
  <div
    v-if="props.trace.length > 0 || props.status === 'streaming'"
    :class="{ 'trace-block--live': streaming }"
    class="trace-block"
  >
    <button
      :aria-controls="panelBodyId"
      :aria-expanded="panelOpen"
      class="trace-block__summary"
      type="button"
      @click="togglePanel"
    >
      <span aria-hidden="true" class="trace-block__indicator"></span>
      <span class="trace-block__title">{{ blockTitle }}</span>
      <svg
        aria-hidden="true"
        class="trace-block__chevron"
        fill="none"
        height="14"
        stroke="currentColor"
        stroke-linecap="round"
        stroke-linejoin="round"
        stroke-width="1.8"
        viewBox="0 0 24 24"
        width="14"
      >
        <path d="M6 9l6 6 6-6"/>
      </svg>
    </button>

    <div v-if="panelOpen" :id="panelBodyId" class="trace-block__body">
      <ol class="trace-block__steps">
        <template
          v-for="(item, index) in props.trace"
          :key="item.kind === 'tool' ? `tool-${item.toolCallId}` : `reasoning-${index}`"
        >
          <li
            v-if="item.kind === 'reasoning'"
            class="trace-block__step trace-block__step--reasoning"
          >
            <span aria-hidden="true" class="trace-block__dot"></span>
            <div class="trace-block__content">
              <div class="trace-block__label">思考</div>
              <pre class="trace-block__text">{{ item.text }}</pre>
            </div>
          </li>

          <li
            v-else
            :class="{ 'trace-block__step--running': item.status === 'running' }"
            class="trace-block__step"
          >
            <span aria-hidden="true" class="trace-block__dot"></span>
            <div class="trace-block__content">
              <button
                :aria-controls="toolBodyId(item.toolCallId)"
                :aria-expanded="isToolExpanded(item.toolCallId)"
                class="trace-block__tool-header"
                type="button"
                @click="toggleTool(item.toolCallId)"
              >
                <span class="trace-block__tool-action">{{ toolAction(item.toolName) }}</span>
                <span
                  v-if="item.toolName !== toolAction(item.toolName)"
                  class="trace-block__tool-name"
                >
                  {{ item.toolName }}
                </span>
                <svg
                  aria-hidden="true"
                  class="trace-block__tool-chevron"
                  fill="none"
                  height="12"
                  stroke="currentColor"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="1.8"
                  viewBox="0 0 24 24"
                  width="12"
                >
                  <path d="M6 9l6 6 6-6"/>
                </svg>
              </button>

              <div
                v-if="isToolExpanded(item.toolCallId)"
                :id="toolBodyId(item.toolCallId)"
                class="trace-block__detail"
              >
                <div class="trace-block__label">参数原文</div>
                <pre class="trace-block__text">{{ item.args }}</pre>
                <div class="trace-block__label trace-block__label--spaced">结果原文</div>
                <pre class="trace-block__text">{{ item.result }}</pre>
              </div>
            </div>
          </li>
        </template>
      </ol>
    </div>
  </div>
</template>

<style lang="scss" scoped>
.trace-block {
  width: 100%;
  min-width: 0;
}

.trace-block__summary {
  display: inline-flex;
  gap: var(--tk-space-2);
  align-items: center;
  padding: 2px 4px 2px 0;
  font: inherit;
  font-size: var(--tk-font-xs);
  line-height: 1.5;
  color: var(--tk-assistant-muted);
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: var(--tk-radius-tag);
  transition: color var(--tk-assistant-motion-fast);

  &:hover {
    color: var(--tk-assistant-ink);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-assistant-accent);
    outline-offset: 2px;
  }
}

.trace-block__indicator {
  flex: none;
  width: 6px;
  height: 6px;
  background: var(--tk-assistant-muted);
  border-radius: 50%;
  opacity: 0.55;
  transition: background var(--tk-assistant-motion-fast),
  opacity var(--tk-assistant-motion-fast);
}

.trace-block--live .trace-block__indicator {
  background: var(--tk-assistant-accent);
  opacity: 1;
  animation: trace-pulse 1.4s ease-in-out infinite;
}

.trace-block__title {
  font-weight: 600;
}

.trace-block__chevron {
  color: currentcolor;
  transition: transform var(--tk-assistant-motion-fast);
}

.trace-block__summary[aria-expanded='true'] .trace-block__chevron {
  transform: rotate(180deg);
}

.trace-block__body {
  padding: var(--tk-space-3) 0 var(--tk-space-1) 2px;
}

.trace-block__steps {
  display: flex;
  flex-direction: column;
  padding: 0;
  margin: 0;
  list-style: none;
}

.trace-block__step {
  position: relative;
  display: flex;
  gap: var(--tk-space-3);
  padding-bottom: var(--tk-space-3);

  &:last-child {
    padding-bottom: 0;
  }

  &:not(:last-child)::before {
    position: absolute;
    top: 12px;
    bottom: -6px;
    left: 2.5px;
    width: 1px;
    content: '';
    background: var(--tk-assistant-hairline);
  }
}

.trace-block__dot {
  flex: none;
  width: 6px;
  height: 6px;
  margin-top: 6px;
  background: var(--tk-assistant-muted);
  border-radius: 50%;
  opacity: 0.7;
}

.trace-block__step--reasoning .trace-block__dot {
  background: transparent;
  border: 1px solid var(--tk-assistant-muted);
}

.trace-block__step--running .trace-block__dot {
  background: var(--tk-assistant-accent);
  opacity: 1;
  animation: trace-pulse 1.4s ease-in-out infinite;
}

.trace-block__content {
  flex: 1;
  min-width: 0;
}

.trace-block__label {
  margin-bottom: var(--tk-space-1);
  font-size: var(--tk-font-badge);
  font-weight: 600;
  line-height: 18px;
  color: var(--tk-assistant-muted);
  letter-spacing: 0.4px;
}

.trace-block__label--spaced {
  margin-top: var(--tk-space-2);
}

.trace-block__text {
  max-height: 240px;
  margin: 0;
  overflow: auto;
  font-family: var(--tk-font-sans);
  font-size: var(--tk-font-xs);
  line-height: 1.7;
  color: var(--tk-assistant-ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.trace-block__tool-header {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 2px var(--tk-space-2);
  align-items: center;
  max-width: 100%;
  padding: 0;
  font: inherit;
  font-size: var(--tk-font-xs);
  line-height: 18px;
  color: var(--tk-assistant-ink-2);
  text-align: left;
  cursor: pointer;
  background: transparent;
  border: 0;
  border-radius: var(--tk-radius-tag);
  transition: color var(--tk-assistant-motion-fast);

  &:hover {
    color: var(--tk-assistant-ink);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-assistant-accent);
    outline-offset: 2px;
  }
}

.trace-block__tool-action {
  font-weight: 600;
  color: var(--tk-assistant-ink);
}

.trace-block__tool-name {
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  color: var(--tk-assistant-muted);
}

.trace-block__tool-chevron {
  flex: none;
  color: var(--tk-assistant-muted);
  transition: transform var(--tk-assistant-motion-fast);
}

.trace-block__tool-header[aria-expanded='true'] .trace-block__tool-chevron {
  transform: rotate(180deg);
}

.trace-block__detail {
  padding: var(--tk-space-3);
  margin-top: var(--tk-space-2);
  background: var(--tk-assistant-surface);
  border-radius: var(--tk-radius-sm);
}

@media (prefers-reduced-motion: no-preference) {
  .trace-block__body {
    animation: traceBodyIn var(--tk-assistant-motion-base) var(--tk-assistant-ease-out) both;
  }
}

@keyframes traceBodyIn {
  from {
    opacity: 0;
    translate: 0 -4px;
  }
}

@keyframes trace-pulse {
  0%,
  100% {
    opacity: 0.35;
    transform: scale(0.8);
  }

  50% {
    opacity: 1;
    transform: scale(1);
  }
}

@media (prefers-reduced-motion: reduce) {
  .trace-block__summary,
  .trace-block__chevron,
  .trace-block__tool-header,
  .trace-block__tool-chevron {
    transition: none;
  }

  .trace-block__step--running .trace-block__dot,
  .trace-block--live .trace-block__indicator {
    animation: none;
  }
}
</style>
