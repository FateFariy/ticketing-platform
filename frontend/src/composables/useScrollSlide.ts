import type {Ref} from 'vue'
import {nextTick, onBeforeUnmount, onMounted, watch} from 'vue'
import {animate, stagger} from 'animejs'

/** 滑入/滑出的最大位移（px） */
const SLIDE_DISTANCE = 48
/** 视口下沿的滑入区间高度（px） */
const ENTER_ZONE = 180
/** 视口上沿的滑出区间高度（px） */
const EXIT_ZONE = 180
/** 错峰入场的相邻延迟（ms） */
const STAGGER_STEP = 40
/** 错峰入场的延迟上限（ms），避免一批卡片等待过久 */
const STAGGER_MAX_DELAY = 240
/** 错峰入场时长（ms） */
const STAGGER_DURATION = 300
/** 卡片进入视口下沿多少像素后触发错峰入场 */
const REVEAL_EDGE = 24

/** 滚动滑入滑出参数 */
export interface ScrollSlideOptions {
  /** 目标选择器，缺省为容器的直接子元素 */
  selector?: string
  /** 最大位移（px） */
  distance?: number
  /** 滑入区间高度（px），开启错峰后不生效 */
  enterZone?: number
  /** 滑出区间高度（px） */
  exitZone?: number
  /** 进入视口时按批次错峰入场，仅播放一次 */
  stagger?: boolean
}

/**
 * 随滚动滑入滑出：从上沿离开时继续向上滑出；默认从下沿进入时按滚动位置逐步滑入。
 *
 * 开启 stagger 后，进入视口的一批卡片改为错峰淡入上移，首屏与滚动沿用同一节奏；
 * 滑出仍使用独立的 `translate` 属性，与卡片悬停的 `transform` 过渡互不干扰。
 * 分页追加的新元素会自动纳入观察；用户开启减少动态效果时关闭位移与错峰。
 *
 * @param container 列表或区块容器
 * @param options 动效参数
 */
export function useScrollSlide(
  container: Ref<HTMLElement | null>,
  options: ScrollSlideOptions = {},
): void {
  const {
    selector,
    distance = SLIDE_DISTANCE,
    enterZone = ENTER_ZONE,
    exitZone = EXIT_ZONE,
    stagger: staggered = false,
  } = options

  const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
  const offsets = new WeakMap<HTMLElement, number>()
  const entered = new WeakSet<HTMLElement>()
  const animations = new Set<ReturnType<typeof animate>>()
  let targets: HTMLElement[] = []
  let frame = 0
  let mutationObserver: MutationObserver | undefined
  let mounted = false

  function collect(): void {
    const root = container.value
    if (!root) {
      targets = []
      return
    }
    const nodes = selector ? root.querySelectorAll(selector) : root.children
    targets = Array.from(nodes).filter((node): node is HTMLElement => node instanceof HTMLElement)
  }

  function applyOffset(element: HTMLElement, offset: number): void {
    if (offset === 0) {
      element.style.translate = ''
      offsets.delete(element)
    } else {
      element.style.translate = `0 ${offset.toFixed(1)}px`
      offsets.set(element, offset)
    }
  }

  function revertAnimations(): void {
    for (const animation of animations) {
      animation.revert()
    }
    animations.clear()
  }

  function playBatch(batch: HTMLElement[]): void {
    if (batch.length === 0 || motionQuery.matches) return
    const animation = animate(batch, {
      opacity: [0, 1],
      translateY: [distance, 0],
      duration: STAGGER_DURATION,
      delay: stagger(STAGGER_STEP, {
        modifier: (value) => Math.min(value, STAGGER_MAX_DELAY),
      }),
      ease: 'out(2)',
      onComplete: () => animations.delete(animation),
    })
    animations.add(animation)
  }

  function update(): void {
    frame = 0
    if (!mounted) return
    if (motionQuery.matches) {
      revertAnimations()
      for (const element of targets) applyOffset(element, 0)
      return
    }
    const viewportHeight = window.innerHeight
    const measured: { element: HTMLElement; offset: number }[] = []
    const batch: HTMLElement[] = []
    for (const element of targets) {
      const current = offsets.get(element) ?? 0
      const rect = element.getBoundingClientRect()
      // 减去当前位移得到未变换时的位置，避免位移反过来影响测量结果
      const top = rect.top - current
      const bottom = rect.bottom - current
      if (staggered && !entered.has(element) && top <= viewportHeight - REVEAL_EDGE) {
        entered.add(element)
        batch.push(element)
      }
      if (bottom < -exitZone || (!staggered && top > viewportHeight + distance)) {
        measured.push({element, offset: 0})
        continue
      }
      let offset = 0
      // 错峰模式下入场由批驱动，这里仅保留上沿滑出
      if (staggered) {
        if (bottom < exitZone) {
          offset = -distance * Math.min(1, Math.max(0, (exitZone - bottom) / exitZone))
        }
      } else if (top > viewportHeight - enterZone) {
        offset = distance * Math.min(1, Math.max(0, (top - (viewportHeight - enterZone)) / enterZone))
      } else if (bottom < exitZone) {
        offset = -distance * Math.min(1, Math.max(0, (exitZone - bottom) / exitZone))
      }
      measured.push({element, offset})
    }
    // 先统一读取位置，再统一写入样式，避免同一帧内反复触发布局
    for (const {element, offset} of measured) applyOffset(element, offset)
    playBatch(batch)
  }

  function schedule(): void {
    if (frame || !mounted) return
    frame = window.requestAnimationFrame(update)
  }

  function bindContainer(root: HTMLElement | null): void {
    mutationObserver?.disconnect()
    collect()
    if (root) {
      mutationObserver = new MutationObserver(() => {
        void nextTick(() => {
          collect()
          schedule()
        })
      })
      mutationObserver.observe(root, {childList: true, subtree: Boolean(selector)})
    }
    schedule()
  }

  onMounted(() => {
    mounted = true
    bindContainer(container.value)
    window.addEventListener('scroll', schedule, {passive: true})
    window.addEventListener('resize', schedule, {passive: true})
    motionQuery.addEventListener('change', schedule)
  })

  watch(container, bindContainer)

  onBeforeUnmount(() => {
    mounted = false
    if (frame) window.cancelAnimationFrame(frame)
    frame = 0
    mutationObserver?.disconnect()
    mutationObserver = undefined
    revertAnimations()
    window.removeEventListener('scroll', schedule)
    window.removeEventListener('resize', schedule)
    motionQuery.removeEventListener('change', schedule)
    for (const element of targets) applyOffset(element, 0)
    targets = []
  })
}
