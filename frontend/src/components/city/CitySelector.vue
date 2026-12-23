<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'

import { ALL_CITIES, HOT_CITIES, NATIONWIDE } from '@/constants/cities'
import type { CityOption } from '@/constants/cities'

const props = defineProps<{ modelValue: string; triggerLabel?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()

const query = ref('')
const isOpen = ref(false)
const highlightIndex = ref(0)
const searchInput = ref<HTMLInputElement | null>(null)
const root = ref<HTMLElement | null>(null)

/** 全国常驻项：拼音固定为 quanguo */
const NATIONWIDE_OPTION: CityOption = { name: NATIONWIDE, pinyin: 'quanguo' }

/** 热门分组：全国常驻首项，其后为热门城市 */
const hotOptions = computed<CityOption[]>(() => [NATIONWIDE_OPTION, ...HOT_CITIES])

/** 全部城市分组：排除热门城市，避免与上一分组重复 */
const allOptions = computed<CityOption[]>(() => {
  const hotNames = new Set(HOT_CITIES.map((city) => city.name))
  return ALL_CITIES.filter((city) => !hotNames.has(city.name))
})

/** 中文名或小写拼音命中搜索词 */
function matches(option: CityOption, keyword: string): boolean {
  if (!keyword) {
    return true
  }
  return option.name.includes(keyword) || option.pinyin.includes(keyword.toLowerCase())
}

/** 热门分组过滤结果：全国不受搜索影响，始终常驻 */
const filteredHot = computed<CityOption[]>(() => {
  const keyword = query.value.trim()
  return hotOptions.value.filter((option) => option.name === NATIONWIDE || matches(option, keyword))
})

/** 全部城市分组过滤结果 */
const filteredAll = computed<CityOption[]>(() => {
  const keyword = query.value.trim()
  if (!keyword) {
    return allOptions.value
  }
  return allOptions.value.filter((option) => matches(option, keyword))
})

/** 扁平候选列表，供方向键跨分组连续移动 */
const filteredOptions = computed<CityOption[]>(() => [...filteredHot.value, ...filteredAll.value])

/** 除「全国」外是否有匹配城市，决定空态文案是否展示 */
const hasCityMatch = computed(() =>
  filteredOptions.value.some((option) => option.name !== NATIONWIDE),
)

/** 当前键盘高亮下标，过滤结果为空时为 -1 */
const activeIndex = computed(() => {
  const length = filteredOptions.value.length
  if (length === 0) {
    return -1
  }
  return Math.min(Math.max(highlightIndex.value, 0), length - 1)
})

/** 当前键盘高亮候选 */
const highlightedOption = computed<CityOption | undefined>(() => {
  const index = activeIndex.value
  return index < 0 ? undefined : filteredOptions.value[index]
})

/** 搜索词变化时回到首个候选 */
function resetHighlight(): void {
  highlightIndex.value = 0
}

/** 打开面板时清空搜索，并把键盘高亮定位到当前城市 */
function openPanel(): void {
  query.value = ''
  const currentIndex = filteredOptions.value.findIndex((option) => option.name === props.modelValue)
  highlightIndex.value = currentIndex >= 0 ? currentIndex : 0
  isOpen.value = true
  void nextTick(() => searchInput.value?.focus())
}

/** 关闭面板 */
function closePanel(): void {
  isOpen.value = false
}

/** 触发按钮切换面板 */
function togglePanel(): void {
  if (isOpen.value) {
    closePanel()
    return
  }
  openPanel()
}

/** 鼠标悬停同步键盘高亮，避免方向键从旧位置继续 */
function setHighlight(index: number): void {
  highlightIndex.value = index
}

/** 方向键循环移动高亮候选 */
function moveHighlight(step: number): void {
  const length = filteredOptions.value.length
  if (length === 0) {
    return
  }
  const current = activeIndex.value < 0 ? 0 : activeIndex.value
  highlightIndex.value = (current + step + length) % length
}

/** 选中候选后回写受控值并关闭面板 */
function selectOption(option: CityOption): void {
  emit('update:modelValue', option.name)
  closePanel()
}

/** 面板键盘操作：Esc 关闭、方向键移动、回车或空格选中 */
function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    event.preventDefault()
    closePanel()
    return
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveHighlight(1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveHighlight(-1)
    return
  }
  if (event.key === 'Enter' || event.key === ' ') {
    const option = highlightedOption.value
    if (!option) {
      return
    }
    event.preventDefault()
    selectOption(option)
  }
}

/** 面板打开时，焦点在面板之外也允许 Esc 关闭 */
function handleDocumentKeydown(event: KeyboardEvent): void {
  if (!isOpen.value || event.defaultPrevented || event.key !== 'Escape') {
    return
  }
  event.preventDefault()
  closePanel()
}

/** 点击面板与触发器之外关闭面板 */
function handleDocumentClick(event: MouseEvent): void {
  if (!isOpen.value || root.value?.contains(event.target as Node)) {
    return
  }
  closePanel()
}

onMounted(() => {
  document.addEventListener('keydown', handleDocumentKeydown)
  document.addEventListener('click', handleDocumentClick)
})
onBeforeUnmount(() => {
  document.removeEventListener('keydown', handleDocumentKeydown)
  document.removeEventListener('click', handleDocumentClick)
})
</script>

<template>
  <div ref="root" class="city-selector">
    <button
      class="city-selector__trigger"
      type="button"
      aria-haspopup="dialog"
      :aria-expanded="isOpen"
      @click="togglePanel"
    >
      <span class="city-selector__label">{{ triggerLabel ?? modelValue }}</span>
      <span class="city-selector__arrow" :class="{ 'is-open': isOpen }" aria-hidden="true">▾</span>
    </button>

    <div
      v-if="isOpen"
      class="city-selector__panel"
      role="dialog"
      aria-label="选择城市"
      @keydown="handleKeydown"
    >
      <div class="city-selector__search">
        <svg viewBox="0 0 16 16" aria-hidden="true">
          <circle cx="7" cy="7" r="4.6" stroke-width="1.4"></circle>
          <path d="M10.4 10.4 14 14" stroke-width="1.4" stroke-linecap="round"></path>
        </svg>
        <input
          ref="searchInput"
          v-model="query"
          class="city-selector__input"
          type="text"
          placeholder="搜索城市或拼音"
          aria-label="搜索城市"
          @input="resetHighlight"
        />
      </div>

      <div class="city-selector__scroll">
        <p class="city-selector__group">热门城市</p>
        <div class="city-selector__grid">
          <div
            v-for="(option, index) in filteredHot"
            :key="option.name"
            class="city-selector__chip"
            :class="{
              'is-active': option.name === modelValue,
              'is-highlighted': index === activeIndex,
            }"
            role="option"
            :aria-selected="option.name === modelValue"
            @mouseenter="setHighlight(index)"
            @click="selectOption(option)"
          >
            {{ option.name }}
          </div>
        </div>

        <p class="city-selector__group">全部城市</p>
        <div class="city-selector__grid">
          <div
            v-for="(option, index) in filteredAll"
            :key="option.name"
            class="city-selector__chip"
            :class="{
              'is-active': option.name === modelValue,
              'is-highlighted': filteredHot.length + index === activeIndex,
            }"
            role="option"
            :aria-selected="option.name === modelValue"
            @mouseenter="setHighlight(filteredHot.length + index)"
            @click="selectOption(option)"
          >
            {{ option.name }}
          </div>
        </div>

        <p class="city-selector__empty" :class="{ 'is-on': query.trim() && !hasCityMatch }">
          没有找到匹配的城市
        </p>
      </div>

      <p class="city-selector__tip">切换城市后将按所选城市的演出与场次展示</p>
    </div>
  </div>
</template>

<style scoped lang="scss">
.city-selector {
  position: relative;
  z-index: 20;
  display: inline-flex;
}

.city-selector__trigger {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 9px;
  font-family: inherit;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text-secondary);
  background: transparent;
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    color 0.16s,
    background 0.16s;

  &:hover {
    color: var(--tk-color-primary);
    background: rgb(18 19 22 / 4%);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }
}

.city-selector__arrow {
  font-size: 10px;
  color: var(--tk-color-text-secondary);
  transition:
    color 160ms ease,
    rotate 200ms ease;

  .city-selector__trigger:hover & {
    color: var(--tk-color-primary);
  }

  &.is-open {
    color: var(--tk-color-primary);
    rotate: 180deg;
  }
}

.city-selector__panel {
  position: absolute;
  top: calc(100% + var(--tk-space-3));
  left: calc(-1 * var(--tk-space-2));
  z-index: 2;
  width: 384px;
  padding: var(--tk-space-3) 14px;
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-panel);
}

@media (prefers-reduced-motion: no-preference) {
  .city-selector__panel {
    animation: cityIn 200ms cubic-bezier(0.16, 1, 0.3, 1) both;
  }
}

@keyframes cityIn {
  from {
    translate: 0 -6px;
    scale: 0.99;
  }
}

.city-selector__search {
  position: relative;
}

.city-selector__search svg {
  position: absolute;
  top: 10px;
  left: 10px;
  width: 14px;
  height: 14px;
  fill: none;
  stroke: var(--tk-color-placeholder);
  pointer-events: none;
}

.city-selector__input {
  width: 100%;
  height: 34px;
  padding: 0 10px 0 30px;
  font-family: inherit;
  font-size: 13px;
  color: var(--tk-color-text);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-field-border);
  border-radius: var(--tk-radius-sm);
  outline: none;
  transition: border-color 160ms ease;

  &::placeholder {
    color: var(--tk-color-placeholder);
  }

  &:focus {
    border-color: var(--tk-color-primary);
  }
}

.city-selector__scroll {
  max-height: 292px;
  margin-top: 10px;
  overflow-y: auto;
  overscroll-behavior: contain;
  -webkit-mask-image: linear-gradient(to bottom, #000 calc(100% - 16px), transparent 100%);
  mask-image: linear-gradient(to bottom, #000 calc(100% - 16px), transparent 100%);

  &::-webkit-scrollbar {
    width: 6px;
  }

  &::-webkit-scrollbar-thumb {
    background: var(--tk-color-border);
    border-radius: 3px;
  }

  &::-webkit-scrollbar-thumb:hover {
    background: var(--tk-color-text-muted);
  }
}

.city-selector__group {
  margin: 10px 0 8px;
  font-size: 11px;
  line-height: 16px;
  color: var(--tk-color-text-muted);
  letter-spacing: 0.4px;

  &:first-child {
    margin-top: 0;
  }
}

.city-selector__grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  column-gap: var(--tk-space-2);
  row-gap: 2px;
}

.city-selector__chip {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  height: 32px;
  padding: 0 2px;
  font-size: 13px;
  color: var(--tk-color-text-secondary);
  cursor: pointer;
  transition: color 150ms ease;

  &:hover,
  &.is-highlighted {
    color: var(--tk-color-primary);
  }

  &.is-active {
    color: var(--tk-color-primary);
    font-weight: 500;
  }
}

.city-selector__empty {
  display: none;
  padding: 26px 0;
  font-size: var(--tk-font-xs);
  color: var(--tk-color-text-muted);
  text-align: center;

  &.is-on {
    display: block;
  }
}

.city-selector__tip {
  margin-top: 10px;
  padding-top: 10px;
  font-size: 11px;
  line-height: 16px;
  color: var(--tk-color-placeholder);
  border-top: 1px solid var(--tk-color-divider);
}
</style>
