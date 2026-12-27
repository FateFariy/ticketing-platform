<script lang="ts" setup>
import {onMounted} from 'vue'

import {listFavorite} from '@/api/user'

import FavoriteCardGrid from './components/FavoriteCardGrid.vue'
import FavoritePagination from './components/FavoritePagination.vue'
import {useFavorites} from './composables/useFavorites'

const {
  page,
  pageSize,
  items,
  total,
  failed,
  failedMessage,
  goToPage,
  retry,
  optimisticRemove,
  settleRemove,
} = useFavorites({listFavorite})

onMounted(() => {
  void retry()
})

/** 仅在取消收藏时乐观移除卡片，新增收藏不改变当前列表 */
function handleOptimistic(favorited: boolean, programId: string): void {
  if (!favorited) optimisticRemove(programId)
}

/** 取消请求结算后恢复卡片或刷新当前页 */
function handleChange(favorited: boolean, programId: string): void {
  void settleRemove(favorited, programId)
}
</script>

<template>
  <section class="favorite-list">
    <div class="favorite-list__head">
      <h1 class="favorite-list__title">我的收藏</h1>
      <div class="favorite-list__kicker">My Account</div>
    </div>

    <div v-if="failed" class="favorite-list__state">
      <p class="favorite-list__state-text">{{ failedMessage }}</p>
      <button class="favorite-list__action" type="button" @click="retry">重试</button>
    </div>

    <p v-else-if="items.length === 0" class="favorite-list__empty">
      还没有收藏的演出，去首页逛逛吧。
    </p>

    <template v-else>
      <FavoriteCardGrid :items="items" @change="handleChange" @optimistic="handleOptimistic"/>
      <FavoritePagination :page="page" :page-size="pageSize" :total="total" @change="goToPage"/>
    </template>
  </section>
</template>

<style lang="scss" scoped>
.favorite-list {
  display: flex;
  flex-direction: column;
}

.favorite-list__head {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

.favorite-list__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-page-title);
  font-weight: 900;
  line-height: 1.25;
  letter-spacing: 1px;
}

.favorite-list__kicker {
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

.favorite-list__state {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-4);
  align-items: center;
  margin-top: 48px;
}

.favorite-list__state-text {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
  line-height: 20px;
}

.favorite-list__empty {
  margin: 48px 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-chip);
  line-height: 20px;
}

.favorite-list__action {
  padding: var(--tk-space-2) var(--tk-space-4);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}
</style>
