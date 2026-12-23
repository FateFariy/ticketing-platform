<script setup lang="ts">
import { ArrowLeft } from '@element-plus/icons-vue'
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
        <div class="program-detail__poster-wrap">
          <figure class="program-detail__poster">
            <ImageWithFallback :src="program.imageUrl" :alt="program.title" fit="contain" />
          </figure>
        </div>

        <div class="program-detail__info">
          <h2 class="program-detail__title">{{ program.title }}</h2>

          <div class="program-detail__tags">
            <span
              v-for="(genre, index) in program.genres"
              :key="genre"
              class="program-detail__tag"
              :class="{ 'is-ink': index === 0 }"
            >
              {{ genre }}
            </span>
            <span class="program-detail__tag">{{ program.city }}</span>
            <span
              v-if="program.limitPerUser > 0"
              class="program-detail__tag is-acid"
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

          <div class="program-detail__rule"></div>

          <section class="program-detail__picker" aria-label="选择场次">
            <div class="program-detail__sec-head">
              <h2 class="program-detail__picker-title">选择场次</h2>
            </div>
            <p v-if="showTimes.length === 0" class="program-detail__empty">暂无场次</p>
            <ShowTimePicker
              v-else
              :items="showTimes"
              :selected-id="selectedShowTimeId"
              @select="selectShowTime"
            />
          </section>

          <div class="program-detail__rule"></div>

          <section class="program-detail__picker" aria-label="选择票档">
            <div class="program-detail__sec-head">
              <h2 class="program-detail__picker-title">选择票档</h2>
            </div>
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
              <span class="program-detail__favorite-icon" aria-hidden="true">{{
                favorited ? '★' : '☆'
              }}</span>
              <span>{{ favorited ? '已收藏' : '收藏' }}</span>
            </button>
          </div>
        </div>
      </section>

      <section class="program-detail__intro" aria-label="演出介绍">
        <div class="program-detail__intro-head">
          <h2 class="program-detail__intro-title">演出介绍</h2>
          <span class="program-detail__kicker">About</span>
        </div>
        <p class="program-detail__description">{{ program.description }}</p>
        <div v-if="program.detailImageUrls.length > 0" class="program-detail__gallery">
          <figure
            v-for="(url, index) in program.detailImageUrls"
            :key="`${index}-${url}`"
            class="program-detail__shot"
          >
            <img :src="url" :alt="`${program.title} 详情图 ${index + 1}`" />
          </figure>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped lang="scss">
.program-detail {
  display: flex;
  flex-direction: column;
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
  margin-bottom: 14px;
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
  grid-template-columns: 340px minmax(0, 1fr);
  gap: 42px;
  align-items: start;
}

.program-detail__poster-wrap {
  position: relative;

  &::before {
    position: absolute;
    top: -14px;
    right: -14px;
    width: 56%;
    height: 60%;
    content: '';
    background: var(--tk-color-primary);
    border-radius: 2px;
  }
}

.program-detail__poster {
  position: relative;
  margin: 0;
  overflow: hidden;
  aspect-ratio: 3 / 4;
  background: var(--tk-color-ink);
  border-radius: 2px;
}

.program-detail__info {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding-top: 2px;
}

.program-detail__title {
  margin: 0;
  color: var(--tk-color-ink);
  font-family: var(--tk-font-serif);
  font-size: 38px;
  font-weight: 900;
  line-height: 1.3;
  letter-spacing: 0.5px;
}

.program-detail__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: 14px;
}

.program-detail__tag {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 9px;
  color: var(--tk-color-ink-2);
  font-size: var(--tk-font-xs);
  line-height: 1;
  white-space: nowrap;
  background: transparent;
  border: 1px solid var(--tk-color-border);
  border-radius: 2px;

  &.is-ink {
    color: var(--tk-color-paper);
    background: var(--tk-color-ink);
    border-color: var(--tk-color-ink);
  }

  &.is-acid {
    color: var(--tk-color-ink);
    font-weight: 600;
    background: var(--tk-color-acid);
    border-color: var(--tk-color-acid);
  }
}

.program-detail__meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 16px 0 0;
}

.program-detail__meta-row {
  display: flex;
  gap: 6px;
  font-size: var(--tk-font-chip);
  line-height: 28px;

  dt {
    flex: none;
    width: 44px;
    color: var(--tk-color-text-muted);
    letter-spacing: 1px;
  }

  dd {
    margin: 0;
    color: var(--tk-color-ink-2);
  }
}

.program-detail__rule {
  height: 1px;
  margin: 18px 0 14px;
  background: var(--tk-color-border);
}

.program-detail__sec-head {
  display: flex;
  gap: 10px;
  align-items: baseline;
}

.program-detail__picker-title {
  margin: 0;
  color: var(--tk-color-ink);
  font-size: var(--tk-font-md);
  font-weight: 600;
  line-height: 24px;
  letter-spacing: 0.5px;
}

.program-detail__empty {
  margin: 12px 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
}

.program-detail__actions {
  display: flex;
  gap: 16px;
  align-items: center;
  margin-top: 20px;
}

.program-detail__not-on-sale {
  display: inline-flex;
  flex: none;
  gap: var(--tk-space-2);
  align-items: center;
  justify-content: center;
  width: 200px;
  height: 48px;
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-ink-2);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-pill-bg);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-sm);
}

.program-detail__favorite {
  display: inline-flex;
  flex: none;
  gap: 7px;
  align-items: center;
  height: 48px;
  padding: 0 10px;
  color: var(--tk-color-ink-2);
  font: inherit;
  font-size: var(--tk-font-sm);
  font-weight: 500;
  cursor: pointer;
  background: none;
  border: none;
  transition: color 0.16s;

  &:hover,
  &.is-active {
    color: var(--tk-color-primary);
  }

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }
}

.program-detail__favorite-icon {
  font-size: 19px;
  line-height: 1;
}

.program-detail__intro {
  padding-top: 26px;
  margin-top: 40px;
  border-top: 1px solid var(--tk-color-border);
}

.program-detail__intro-head {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

.program-detail__intro-title {
  margin: 0;
  color: var(--tk-color-ink);
  font-family: var(--tk-font-serif);
  font-size: 26px;
  font-weight: 900;
  line-height: 34px;
  letter-spacing: 1px;
}

.program-detail__kicker {
  display: flex;
  gap: 10px;
  align-items: center;
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  letter-spacing: 2.4px;
  text-transform: uppercase;

  &::before {
    flex: none;
    width: 8px;
    height: 8px;
    content: '';
    background: var(--tk-color-primary);
  }
}

.program-detail__description {
  max-width: 1120px;
  margin: 12px 0 0;
  color: var(--tk-color-ink-2);
  font-size: var(--tk-font-action);
  line-height: 1.95;
  text-align: justify;
}

.program-detail__gallery {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-4);
  margin: 22px 0 0;
}

.program-detail__shot {
  margin: 0;
  overflow: hidden;
  border: 1px solid var(--tk-color-border);
  border-radius: 2px;

  img {
    display: block;
    width: 100%;
  }
}

@media (max-width: 1024px) {
  .program-detail__hero {
    grid-template-columns: minmax(0, 1fr);
    gap: var(--tk-space-8);
  }

  .program-detail__poster-wrap {
    max-width: 340px;
  }
}

@media (max-width: 640px) {
  .program-detail__actions {
    flex-direction: column;
    align-items: stretch;
  }

  .program-detail__not-on-sale {
    width: 100%;
  }
}
</style>
