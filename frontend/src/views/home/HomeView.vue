<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import ProgramCard from '@/components/program/ProgramCard.vue'
import { useStaggerReveal } from '@/composables/useStaggerReveal'
import { useHomePrograms } from './composables/useHomePrograms'
import HomeAsidePanel from './components/HomeAsidePanel.vue'
import ProgramCarousel from './components/ProgramCarousel.vue'
import QuickSearchBar from './components/QuickSearchBar.vue'

interface SearchPayload {
  keyword: string
  genres?: string
}

const router = useRouter()

const {
  programs,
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

/** 检索条只做导航，关键词必带，非「全部」时追加 genres */
function handleSearch(payload: SearchPayload): void {
  const query: Record<string, string> = { keyword: payload.keyword }
  if (payload.genres) {
    query.genres = payload.genres
  }
  void router.push({ path: '/search', query })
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
    <QuickSearchBar class="home__search" @search="handleSearch" />

    <div class="home__content">
      <div class="home__layout">
        <ProgramCarousel :items="carouselItems" />

        <aside class="home__aside">
          <HomeAsidePanel :items="saleItems" @select="handleSelect" />
        </aside>
      </div>

      <section class="home__hot" aria-label="热门演出">
        <h2 class="home__section-title">热门演出</h2>

        <div v-if="hotItems.length > 0" ref="gridRef" class="home__grid">
          <ProgramCard
            v-for="item in hotItems"
            :key="item.programId"
            :item="item"
            :to="detailPath(item.programId)"
            :badge="item.genres[0]"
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
  gap: var(--tk-space-6);
}

.home__content {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-8);
}

.home__layout {
  display: grid;
  grid-template-columns: minmax(0, 880px) minmax(0, 376px);
  gap: var(--tk-space-6);
  align-items: stretch;
}

.home__section-title {
  margin: 0 0 var(--tk-space-3);
  font-size: var(--tk-font-lg);
  font-weight: 700;
  color: var(--tk-color-text);
}

.home__grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: calc(var(--tk-space-8) * 2);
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
  }

  .home__grid {
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  }
}

@media (max-width: 640px) {
  .home__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
