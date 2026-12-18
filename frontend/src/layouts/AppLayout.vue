<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'

import CitySelector from '@/components/city/CitySelector.vue'
import HeaderUserMenu from '@/components/HeaderUserMenu.vue'
import LoginModal from '@/components/LoginModal.vue'
import MeSidebar from '@/components/me/MeSidebar.vue'
import { useAuthStore } from '@/stores/auth'
import { useCityStore } from '@/stores/city'
import { open as openLoginModal } from '@/stores/loginModal'

const auth = useAuthStore()
const cityStore = useCityStore()
const route = useRoute()

/** 「我的」域页面按路由元信息决定是否展示侧栏 */
const showMeSidebar = computed(() => route.meta.meSidebar === true)

/** 顶栏导航按当前路由高亮，离开对应页面后不再保持选中态 */
const navItems = [
  { path: '/', label: '首页' },
  { path: '/assistant', label: 'AI 助手' },
] as const

/** 主动登录不记录回跳路径，登录后停留在当前页面 */
function handleLoginClick(): void {
  openLoginModal()
}
</script>

<template>
  <div class="tk-layout">
    <header class="tk-header">
      <div class="tk-header__inner">
        <div class="tk-header__left">
          <RouterLink class="tk-brand" to="/">
            <span class="tk-brand__mark">票</span>
            <span class="tk-brand__name">聚票</span>
          </RouterLink>
          <CitySelector :model-value="cityStore.city" @update:model-value="cityStore.selectCity" />
          <nav class="tk-nav">
            <RouterLink
              v-for="item in navItems"
              :key="item.path"
              class="tk-nav__link"
              :class="{ 'is-active': route.path === item.path }"
              :to="item.path"
            >
              {{ item.label }}
            </RouterLink>
          </nav>
        </div>

        <div class="tk-header__right">
          <HeaderUserMenu v-if="auth.isLoggedIn" />
          <button v-else class="tk-login" type="button" @click="handleLoginClick">登录</button>
        </div>
      </div>
    </header>

    <main class="tk-main" :class="{ 'tk-main--me': showMeSidebar }">
      <div class="tk-container" :class="{ 'tk-container--me': showMeSidebar }">
        <MeSidebar v-if="showMeSidebar" />
        <div class="tk-content">
          <router-view />
        </div>
      </div>
    </main>

    <LoginModal />
  </div>
</template>

<style scoped lang="scss">
.tk-layout {
  min-height: 100vh;
  background: var(--tk-color-bg);
  color: var(--tk-color-text);
}

.tk-header {
  position: sticky;
  top: 0;
  z-index: 10;
  height: var(--tk-header-height);
  background: var(--tk-color-surface);
  border-bottom: 1px solid var(--tk-color-border);
}

.tk-header__inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 100%;
  max-width: var(--tk-content-max-width);
  margin: 0 auto;
  padding: 0 var(--tk-space-7);
}

.tk-header__left {
  display: flex;
  align-items: center;
  gap: var(--tk-space-7);
}

.tk-header__right {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
}

.tk-brand {
  display: flex;
  align-items: center;
  gap: var(--tk-space-2);
  color: var(--tk-color-text);
  text-decoration: none;
}

.tk-brand__mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  font-size: var(--tk-font-sm);
  font-weight: 700;
  color: var(--tk-color-on-primary);
  background: var(--tk-color-primary);
  border-radius: var(--tk-radius-sm);
}

.tk-brand__name {
  font-size: var(--tk-font-lg);
  font-weight: 700;
  letter-spacing: 1.2px;
}

.tk-nav {
  display: flex;
  align-items: center;
  gap: var(--tk-space-6);
}

.tk-nav__link {
  position: relative;
  display: flex;
  align-items: center;
  height: var(--tk-header-height);
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text-secondary);
  text-decoration: none;
  transition: color 0.2s;

  &:hover {
    color: var(--tk-color-text);
  }

  &.is-active {
    font-weight: 600;
    color: var(--tk-color-text);

    &::after {
      position: absolute;
      bottom: var(--tk-space-5);
      left: 50%;
      width: 28px;
      height: 2px;
      content: '';
      background: var(--tk-color-primary);
      border-radius: 1px;
      transform: translateX(-50%);
    }
  }
}

.tk-login {
  padding: 0;
  font-family: inherit;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text);
  background: none;
  border: none;
  cursor: pointer;
}

.tk-main {
  padding: var(--tk-space-6) 0;
}

.tk-main--me {
  padding: 0;
}

.tk-container {
  max-width: var(--tk-content-max-width);
  margin: 0 auto;
  padding: 0 var(--tk-space-6);
}

.tk-container--me {
  --me-sidebar-width: 224px;

  display: grid;
  grid-template-columns: var(--me-sidebar-width) minmax(0, 1fr);
  gap: var(--tk-space-6);
  align-items: stretch;
}

.tk-content {
  min-width: 0;
}

.tk-container--me > .tk-content {
  padding: var(--tk-space-6) 0;
}

@media (max-width: 900px) {
  .tk-container--me {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 768px) {
  .tk-header__inner {
    gap: var(--tk-space-3);
    padding: 0 var(--tk-space-4);
  }

  .tk-nav {
    gap: var(--tk-space-3);
  }
}
</style>
