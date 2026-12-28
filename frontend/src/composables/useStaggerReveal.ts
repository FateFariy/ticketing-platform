import type {Ref} from 'vue'
import {nextTick, onBeforeUnmount, onMounted, watch} from 'vue'
import {animate, stagger} from 'animejs'

/** 入场动画时长 */
const REVEAL_DURATION = 300
/** 相邻条目的入场延迟 */
const REVEAL_STAGGER = 40
/** 入场起始纵向位移 */
const REVEAL_OFFSET_Y = 10
/** 错峰延迟上限，避免长列表尾部卡片等待过久 */
const MAX_STAGGER_DELAY = 320

/**
 * 列表首屏错峰入场：数据首次就绪后播放一次，后续数据变更不重播。
 *
 * 仅动画容器的直接子元素，使用 transform 与 opacity 避免重排，
 * 与滚动滑入的 translate 属性互不覆盖；
 * 用户开启减少动态效果时直接呈现最终状态，不播放动画。
 *
 * @param container 列表容器
 * @param source 列表数据源，返回当前条目数，用于判定首屏数据是否就绪
 */
export function useStaggerReveal(
  container: Ref<HTMLElement | null>,
  source: () => number,
): void {
  let mounted = false
  let played = false
  let animation: ReturnType<typeof animate> | undefined

  function play(): void {
    if (!mounted || played || source() === 0) return
    void nextTick(() => {
      if (played) return
      const targets = Array.from(container.value?.children ?? []).filter(
        (element): element is HTMLElement => element instanceof HTMLElement,
      )
      if (targets.length === 0) return
      played = true
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
      animation = animate(targets, {
        opacity: [0, 1],
        translateY: [REVEAL_OFFSET_Y, 0],
        duration: REVEAL_DURATION,
        delay: stagger(REVEAL_STAGGER, {
          modifier: (value) => Math.min(value, MAX_STAGGER_DELAY),
        }),
        ease: 'out(2)',
      })
    })
  }

  onMounted(() => {
    mounted = true
    play()
  })

  const stopWatch = watch(source, play, {immediate: true})

  onBeforeUnmount(() => {
    stopWatch()
    animation?.revert()
    animation = undefined
  })
}
