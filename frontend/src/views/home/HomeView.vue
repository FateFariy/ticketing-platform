<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'

import ProgramCard from '@/components/program/ProgramCard.vue'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { useHomePrograms } from './composables/useHomePrograms'
import HomeAsidePanel from './components/HomeAsidePanel.vue'
import ProgramCarousel from './components/ProgramCarousel.vue'
import QuickSearchBar from './components/QuickSearchBar.vue'

interface SearchPayload {
  keyword: string
}

const router = useRouter()

const {
  programs,
  total,
  failed,
  loadInitial,
  loadMore,
  loadingMore,
  loadMoreFailed,
  hasMore,
  carouselItems,
  saleItems,
  hotItems,
} = useHomePrograms()

/** 热门网格容器，用于首屏错峰入场 */
const gridRef = ref<HTMLElement | null>(null)
useStaggerReveal(gridRef, () => hotItems.value.length)

/** 热门区底部的 IntersectionObserver 哨兵 */
const sentinel = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | undefined

/** 失败提示展示时长 */
const RETRY_MESSAGE_DURATION = 3000

/** 失败时以自动消失的消息提示替换常驻重试入口 */
function notifyFailure(): void {
  ElMessage({
    message: '加载失败，请切换城市或稍后刷新重试',
    type: 'warning',
    duration: RETRY_MESSAGE_DURATION,
    showClose: false,
  })
}

watch(failed, (value) => {
  if (value) {
    notifyFailure()
  }
})

watch(loadMoreFailed, (value) => {
  if (value) {
    notifyFailure()
  }
})

/** 详情深链统一构造 */
function detailPath(programId: string): string {
  return `/programs/${programId}`
}

/** 开售面板整行点击跳详情 */
function handleSelect(programId: string): void {
  void router.push(detailPath(programId))
}

/** 检索条只做导航，关键词随查询串带到检索页 */
function handleSearch(payload: SearchPayload): void {
  void router.push({ path: '/search', query: { keyword: payload.keyword } })
}

onMounted(() => {
  void loadInitial()
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        void loadMore()
      }
    },
    { rootMargin: '200px' },
  )
  if (sentinel.value) {
    observer.observe(sentinel.value)
  }
})

// 内容区随城市或重试重新挂载时，重新绑定哨兵
watch(sentinel, (element, previous) => {
  if (previous && observer) {
    observer.unobserve(previous)
  }
  if (element && observer) {
    observer.observe(element)
  }
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = undefined
})
</script>

<template>
  <div class="home">
    <QuickSearchBar @search="handleSearch" />

    <div class="home__content">
      <div class="home__layout">
        <ProgramCarousel :items="carouselItems" />

        <aside class="home__aside">
          <HomeAsidePanel :items="saleItems" @select="handleSelect" />
        </aside>
      </div>

      <section class="home__hot" aria-labelledby="homeHotTitle">
        <div class="home__hot-head">
          <h2 id="homeHotTitle" class="home__section-title">正在热售</h2>
          <RouterLink v-if="total > 0" class="home__hot-more" to="/search">
            全部 {{ total }} 场 →
          </RouterLink>
        </div>

        <div v-if="hotItems.length > 0" ref="gridRef" class="home__grid">
          <ProgramCard
            v-for="item in hotItems"
            :key="item.programId"
            :item="item"
            :to="detailPath(item.programId)"
          />
        </div>
        <p v-else class="home__empty">暂无推荐的演出</p>

        <div ref="sentinel" class="home__sentinel" aria-hidden="true"></div>

        <div class="home__load-state">
          <template v-if="programs.length > 0">
            <span v-if="loadingMore" class="home__load-text">加载中…</span>
            <span v-else-if="!hasMore" class="home__load-text">没有更多了</span>
          </template>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped lang="scss">
.home {
  display: flex;
  flex-direction: column;
}

.home__content {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-8);
  margin-top: var(--tk-space-6);
}

.home__layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 348px;
  gap: 42px;
  align-items: start;
}

.home__aside {
  padding-top: 2px;
}

.home__hot-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: var(--tk-space-4);
}

.home__section-title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-xl);
  font-weight: 900;
  letter-spacing: 1px;
}

.home__hot-more {
  padding-bottom: 2px;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  border-bottom: 1px solid var(--tk-color-ink);

  &:hover {
    color: var(--tk-color-primary);
    border-color: var(--tk-color-primary);
  }
}

.home__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  column-gap: var(--tk-space-6);
  row-gap: var(--tk-space-7);
  margin-top: var(--tk-space-4);
}

.home__empty {
  margin: 0;
  padding: var(--tk-space-8) 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
  text-align: center;
}

.home__sentinel {
  height: 1px;
}

.home__load-state {
  display: flex;
  justify-content: center;
  min-height: var(--tk-space-8);
  padding: var(--tk-space-4) 0;
}

.home__load-text {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

@media (max-width: 1024px) {
  .home__layout {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--tk-space-6);
  }
}

@media (max-width: 900px) {
  .home__grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .home__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
