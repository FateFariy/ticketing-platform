<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'

import FavoriteCardGrid from './components/FavoriteCardGrid.vue'
import FavoritePagination from './components/FavoritePagination.vue'
import { useFavorites } from './composables/useFavorites'

const router = useRouter()

const {
  page,
  pageSize,
  items,
  total,
  failed,
  failedMessage,
  actionError,
  goToPage,
  retry,
  removeFavorite,
  clearActionError,
} = useFavorites()

onMounted(() => {
  void retry()
})

/** 空态入口回到首页 */
function goHome(): void {
  void router.push('/')
}

/** 取消收藏后清空提示并原地刷新 */
function handleRemove(programId: string): void {
  clearActionError()
  void removeFavorite(programId)
}
</script>

<template>
  <section class="favorite-list">
    <h1 class="favorite-list__title">我的收藏</h1>

    <div v-if="failed" class="favorite-list__state">
      <p class="favorite-list__state-text">{{ failedMessage }}</p>
      <button type="button" class="favorite-list__action" @click="retry">重试</button>
    </div>

    <div v-else-if="items.length === 0" class="favorite-list__state">
      <p class="favorite-list__state-text">暂无收藏</p>
      <button type="button" class="favorite-list__action" @click="goHome">去看演出</button>
    </div>

    <template v-else>
      <p v-if="actionError" class="favorite-list__action-error">{{ actionError }}</p>
      <FavoriteCardGrid :items="items" @remove="handleRemove" />
      <FavoritePagination
        :total="total"
        :page="page"
        :page-size="pageSize"
        @change="goToPage"
      />
    </template>
  </section>
</template>

<style scoped lang="scss">
.favorite-list {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
}

.favorite-list__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-xl);
  font-weight: 600;
}

.favorite-list__state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-4);
  padding: calc(var(--tk-space-8) * 2) 0;
}

.favorite-list__state-text {
  margin: 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-md);
}

.favorite-list__action {
  padding: var(--tk-space-2) var(--tk-space-5);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.favorite-list__action-error {
  margin: 0;
  padding: var(--tk-space-3) var(--tk-space-4);
  color: var(--tk-color-danger);
  font-size: var(--tk-font-sm);
  background: var(--tk-color-danger-soft);
  border-radius: var(--tk-radius-sm);
}
</style>
