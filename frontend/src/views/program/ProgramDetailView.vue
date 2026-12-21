<script setup lang="ts">
import { ArrowLeft, Star, StarFilled } from '@element-plus/icons-vue'
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import ImageWithFallback from '@/components/ImageWithFallback.vue'
import { useAuthStore } from '@/stores/auth'
import { open as openLoginModal } from '@/stores/loginModal'

import PurchaseBar from './components/PurchaseBar.vue'
import ShowTimePicker from './components/ShowTimePicker.vue'
import TicketCategoryPicker from './components/TicketCategoryPicker.vue'
import { useProgramDetail } from './composables/useProgramDetail'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const programId = computed(() => {
  const value = route.params.programId
  return typeof value === 'string' ? value : ''
})

const {
  loading,
  notFound,
  failed,
  program,
  showTimes,
  selectedShowTimeId,
  categories,
  selectedCategoryId,
  remain,
  remainCategoryId,
  remainFailed,
  canPurchase,
  onSale,
  saleStartMs,
  loadDetail,
  selectShowTime,
  selectCategory,
  retryRemain,
  handleSaleStart,
} = useProgramDetail(programId.value)

const favorited = ref(false)

// 路由先设「演出详情」，节目加载完成后覆盖为节目名
watch(program, (value) => {
  if (value) document.title = `${value.title} - 聚票`
})

onMounted(() => {
  void loadDetail()
})

// 购买交接：携带节目与票档进入确认订单页
function handlePurchase(): void {
  if (!canPurchase.value) return
  void router.push({
    path: '/orders/confirm',
    query: { programId: programId.value, ticketCategoryId: selectedCategoryId.value },
  })
}

// 直达详情页时 history.state.back 为空，此时回首页，避免 router.back() 把用户带离站点
function handleBack(): void {
  const state: unknown = window.history.state
  if (
    state &&
    typeof state === 'object' &&
    'back' in state &&
    typeof state.back === 'string' &&
    state.back.length > 0
  ) {
    router.back()
    return
  }
  void router.push('/')
}

// 收藏仅对登录用户开放：未登录时唤起登录弹窗，不改动本地收藏态
function toggleFavorite(): void {
  if (!auth.isLoggedIn) {
    openLoginModal()
    return
  }
  favorited.value = !favorited.value
}
</script>

<template>
  <div class="program-detail">
    <div v-if="loading" class="program-detail__state">加载中…</div>

    <div v-else-if="notFound" class="program-detail__state">
      <p class="program-detail__state-text">节目不存在或已下架</p>
      <RouterLink class="program-detail__action" to="/">返回首页</RouterLink>
    </div>

    <div v-else-if="failed" class="program-detail__state">
      <p class="program-detail__state-text">加载失败，请稍后重试</p>
      <button class="program-detail__action" type="button" @click="loadDetail">重试</button>
    </div>

    <template v-else-if="program">
      <div class="program-detail__header">
        <el-button
          class="program-detail__back"
          circle
          aria-label="返回上一页"
          title="返回上一页"
          @click="handleBack"
        >
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
        <h1 class="program-detail__header-title">演出详情</h1>
      </div>

      <section class="program-detail__hero">
        <div class="program-detail__poster">
          <ImageWithFallback :src="program.imageUrl" :alt="program.title" />
        </div>

        <div class="program-detail__info">
          <h2 class="program-detail__title">{{ program.title }}</h2>

          <div class="program-detail__tags">
            <span v-for="genre in program.genres" :key="genre" class="program-detail__tag">
              {{ genre }}
            </span>
            <span class="program-detail__tag">{{ program.city }}</span>
            <span
              v-if="program.limitPerUser > 0"
              class="program-detail__tag program-detail__tag--limit"
            >
              限购 {{ program.limitPerUser }} 张
            </span>
          </div>

          <dl class="program-detail__meta">
            <div class="program-detail__meta-row">
              <dt>场馆</dt>
              <dd>{{ program.venue }}</dd>
            </div>
            <div class="program-detail__meta-row">
              <dt>艺人</dt>
              <dd>{{ program.artists.join('、') }}</dd>
            </div>
          </dl>

          <section class="program-detail__picker" aria-label="选择场次">
            <h2 class="program-detail__picker-title">选择场次</h2>
            <p v-if="showTimes.length === 0" class="program-detail__empty">暂无场次</p>
            <ShowTimePicker
              v-else
              :items="showTimes"
              :selected-id="selectedShowTimeId"
              @select="selectShowTime"
            />
          </section>

          <section class="program-detail__picker" aria-label="选择票档">
            <h2 class="program-detail__picker-title">选择票档</h2>
            <p v-if="categories.length === 0" class="program-detail__empty">暂无票档</p>
            <TicketCategoryPicker
              v-else
              :items="categories"
              :selected-id="selectedCategoryId"
              :remain-category-id="remainCategoryId"
              :realtime-remain="remain"
              :failed="remainFailed"
              :on-sale="onSale"
              @select="selectCategory"
              @retry="retryRemain"
            />
          </section>

          <div class="program-detail__actions">
            <PurchaseBar v-if="onSale" :disabled="!canPurchase" @purchase="handlePurchase" />
            <div v-else class="program-detail__not-on-sale">
              <span>距开售</span>
              <el-countdown
                :value="saleStartMs"
                format="D 天 HH:mm:ss"
                :value-style="{ color: 'var(--tk-color-primary)', fontSize: 'var(--tk-font-action)' }"
                @finish="handleSaleStart"
              />
            </div>
            <button
              class="program-detail__favorite"
              :class="{ 'is-active': favorited }"
              type="button"
              :aria-pressed="favorited ? 'true' : 'false'"
              @click="toggleFavorite"
            >
              <el-icon class="program-detail__favorite-icon">
                <StarFilled v-if="favorited" />
                <Star v-else />
              </el-icon>
              <span>{{ favorited ? '已收藏' : '收藏' }}</span>
            </button>
          </div>
        </div>
      </section>

      <section class="program-detail__section" aria-label="演出介绍">
        <h2 class="program-detail__section-title">演出介绍</h2>
        <p class="program-detail__description">{{ program.description }}</p>
        <div v-if="program.detailImageUrls.length > 0" class="program-detail__gallery">
          <img
            v-for="(url, index) in program.detailImageUrls"
            :key="`${index}-${url}`"
            class="program-detail__gallery-image"
            :src="url"
            :alt="`${program.title} 详情图 ${index + 1}`"
          />
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped lang="scss">
.program-detail {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
}

.program-detail__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-4);
  padding: calc(var(--tk-space-8) * 2) 0;
}

.program-detail__state-text {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-md);
}

.program-detail__action {
  padding: var(--tk-space-2) var(--tk-space-5);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  text-decoration: none;
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.program-detail__header {
  display: flex;
  align-items: center;
  gap: var(--tk-space-3);
}

.program-detail__header-title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-page-title);
  font-weight: 600;
  line-height: 1.4;
}

.program-detail__back {
  flex: none;
  width: 24px;
  height: 24px;
  padding: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);

  &:hover {
    color: var(--tk-color-accent);
    background: var(--tk-color-selected-soft);
  }
}

.program-detail__hero {
  display: grid;
  grid-template-columns: 400px minmax(0, 1fr);
  gap: var(--tk-space-8);
  align-items: stretch;
}

.program-detail__poster {
  width: 400px;
  overflow: hidden;
}

.program-detail__info {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-4);
  min-width: 0;
}

.program-detail__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-2xl);
  font-weight: 600;
  line-height: 1.4;
}

.program-detail__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--tk-space-2);
}

.program-detail__tag {
  padding: var(--tk-space-1) var(--tk-space-3);
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-xs);
  background: var(--tk-color-pill-bg);
  border-radius: 12px;

  &--limit {
    color: var(--tk-color-limit-text);
    background: var(--tk-color-limit-bg);
  }
}

.program-detail__meta {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-2);
  margin: 0;
}

.program-detail__meta-row {
  display: flex;
  gap: var(--tk-space-4);

  dt {
    flex: 0 0 56px;
    color: var(--tk-color-text-muted);
    font-size: var(--tk-font-sm);
  }

  dd {
    margin: 0;
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-sm);
  }
}

.program-detail__picker {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-3);
  padding-top: var(--tk-space-4);
  border-top: 1px solid var(--tk-color-border);
}

.program-detail__picker-title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.program-detail__empty {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

.program-detail__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--tk-space-3);
  padding-top: var(--tk-space-2);
}

.program-detail__not-on-sale {
  display: inline-flex;
  flex: 0 1 220px;
  min-height: 52px;
  align-items: center;
  justify-content: center;
  gap: var(--tk-space-2);
  padding: var(--tk-space-3) var(--tk-space-5);
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-action);
  background: var(--tk-color-pill-bg);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.program-detail__favorite {
  display: inline-flex;
  min-height: 52px;
  align-items: center;
  justify-content: center;
  gap: var(--tk-space-2);
  padding: var(--tk-space-2) var(--tk-space-5);
  color: var(--tk-color-text-secondary);
  font: inherit;
  font-size: var(--tk-font-action);
  background: var(--tk-color-surface);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover {
    border-color: var(--tk-color-primary);
  }

  &:focus-visible {
    outline: 1px solid var(--tk-color-primary);
    outline-offset: var(--tk-space-1);
  }

  &.is-active {
    color: var(--tk-color-primary);
    background: var(--tk-color-selected-soft);
    border-color: var(--tk-color-primary);
  }
}

.program-detail__favorite-icon {
  font-size: var(--tk-font-lg);
}

.program-detail__section {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-4);
  padding-top: var(--tk-space-6);
  border-top: 1px solid var(--tk-color-border);
}

.program-detail__section-title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-lg);
  font-weight: 600;
}

.program-detail__description {
  margin: 0;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-md);
  line-height: 1.7;
}

.program-detail__gallery {
  display: flex;
  flex-direction: column;
}

.program-detail__gallery-image {
  display: block;
  width: 100%;
  height: auto;
}

@media (max-width: 1024px) {
  .program-detail__hero {
    grid-template-columns: minmax(0, 1fr);
  }

  .program-detail__poster {
    width: 100%;
    max-width: 400px;
    aspect-ratio: 5 / 6;
  }
}

@media (max-width: 640px) {
  .program-detail__actions {
    flex-direction: column;
    align-items: stretch;
  }

  .program-detail__not-on-sale {
    flex: 1 1 100%;
  }
}
</style>
