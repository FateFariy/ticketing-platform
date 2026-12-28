<script lang="ts" setup>
import {computed} from 'vue'

import type {MessageSegment, RunProgramCard} from '@/api/types/assistant'

import ProgramCardItem from './ProgramCardItem.vue'

/** 渲染条目：文本段或已解析到节目卡的卡片段 */
type RenderedItem =
  { type: 'text'; key: string; text: string } | { type: 'card'; key: string; card: RunProgramCard }

const props = defineProps<{
  segments: MessageSegment[]
  cards: RunProgramCard[]
  allowFallback: boolean
}>()

const renderedItems = computed<RenderedItem[]>(() => {
  const cardMap = new Map<string, RunProgramCard>()
  for (const card of props.cards) cardMap.set(card.programId, card)
  const items: RenderedItem[] = []
  let hasCardSegment = false

  props.segments.forEach((segment, index) => {
    if (segment.type === 'text') {
      items.push({type: 'text', key: `text-${index}`, text: segment.text})
      return
    }
    hasCardSegment = true
    const card = cardMap.get(segment.programId)
    if (card) {
      items.push({type: 'card', key: `card-${card.programId}-${index}`, card})
    }
  })

  // 未产出卡片段但已拿到节目卡时按原顺序补齐，避免卡片丢失
  if (props.allowFallback && !hasCardSegment) {
    props.cards.forEach((card, index) => {
      items.push({type: 'card', key: `fallback-${card.programId}-${index}`, card})
    })
  }

  return items
})
</script>

<template>
  <div v-if="renderedItems.length > 0" class="message-segments">
    <template v-for="item in renderedItems" :key="item.key">
      <p v-if="item.type === 'text'" class="message-segments__text">{{ item.text }}</p>
      <ProgramCardItem v-else :card="item.card"/>
    </template>
  </div>
</template>

<style lang="scss" scoped>
.message-segments {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-3);
  min-width: 0;
}

.message-segments__text {
  margin: 0;
  font-size: 15px;
  line-height: 1.8;
  color: var(--tk-assistant-ink);
  letter-spacing: 0.1px;
  white-space: pre-wrap;
  word-break: break-word;
}

@media (max-width: 900px) {
  .message-segments__text {
    font-size: var(--tk-font-sm);
  }
}
</style>
