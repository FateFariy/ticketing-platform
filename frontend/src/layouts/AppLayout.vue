<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, useRoute } from 'vue-router'

import CitySelector from '@/components/city/CitySelector.vue'
import HeaderUserMenu from '@/components/HeaderUserMenu.vue'
import LoginModal from '@/components/LoginModal.vue'
import MeSidebar from '@/components/me/MeSidebar.vue'
import SiteFooter from '@/components/SiteFooter.vue'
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
  { path: '/search', label: '搜索' },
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
        <RouterLink class="tk-brand" to="/">
          <span class="tk-brand__name">聚票</span>
          <span class="tk-brand__sub">Performing Arts</span>
        </RouterLink>
        <CitySelector
          class="tk-header__city"
          :model-value="cityStore.city"
          @update:model-value="cityStore.selectCity"
        />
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

    <SiteFooter />

    <LoginModal />
  </div>
</template>

<style scoped lang="scss">
.tk-layout {
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  background: var(--tk-color-bg);
  color: var(--tk-color-text);
}

.tk-header {
  position: sticky;
  top: 0;
  z-index: 10;
  height: var(--tk-header-height);
  background: var(--tk-color-bg);
  border-bottom: 1px solid var(--tk-color-border);
}

.tk-header__inner {
  display: flex;
  align-items: center;
  height: 100%;
  max-width: var(--tk-content-max-width);
  margin: 0 auto;
  padding: 0 40px;
}

.tk-header__city {
  margin-left: var(--tk-space-7);
}

.tk-header__right {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  margin-left: auto;
}

.tk-brand {
  display: inline-flex;
  flex: none;
  align-items: baseline;
  gap: 10px;
  color: var(--tk-color-text);
  text-decoration: none;
}

.tk-brand__name {
  font-family: var(--tk-font-serif);
  font-size: 24px;
  font-weight: 900;
  line-height: 1;
  letter-spacing: 3px;
}

.tk-brand__sub {
  font-family: var(--tk-font-num);
  font-size: 9px;
  line-height: 1;
  color: var(--tk-color-text-muted);
  text-transform: uppercase;
  letter-spacing: 2.2px;
}

.tk-nav {
  display: flex;
  align-items: stretch;
  height: var(--tk-header-height);
  margin-left: var(--tk-space-3);
}

.tk-nav__link {
  position: relative;
  display: flex;
  align-items: center;
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
  text-decoration: none;
  white-space: nowrap;
  transition: color 0.16s;

  &:hover {
    color: var(--tk-color-text);
  }

  &.is-active {
    color: var(--tk-color-text);
    font-weight: 600;

    &::after {
      position: absolute;
      bottom: 20px;
      left: 50%;
      width: 24px;
      height: 2px;
      margin-left: -12px;
      content: '';
      background: var(--tk-color-primary);
    }
  }
}

.tk-login {
  display: inline-flex;
  align-items: center;
  height: 38px;
  padding: 0 var(--tk-space-5);
  color: var(--tk-color-paper);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  font-weight: 500;
  white-space: nowrap;
  background: var(--tk-color-ink);
  border: 0;
  border-radius: 999px;
  cursor: pointer;
  transition:
    background 0.16s,
    color 0.16s;

  &:hover {
    color: var(--tk-color-on-primary);
    background: var(--tk-color-primary);
  }
}

.tk-main {
  flex: 1;
  padding: var(--tk-space-5) 0 var(--tk-space-7);
}

.tk-main--me {
  padding: 0;
}

.tk-container {
  max-width: var(--tk-content-max-width);
  margin: 0 auto;
  padding: 0 40px;
}

.tk-container--me {
  --me-sidebar-width: 236px;

  display: grid;
  grid-template-columns: var(--me-sidebar-width) minmax(0, 1fr);
  gap: var(--tk-space-6);
  align-items: stretch;
  padding: 0 40px;
}

.tk-content {
  min-width: 0;
}

.tk-container--me > .tk-content {
  padding: var(--tk-space-5) 0 var(--tk-space-8);
}

@media (max-width: 900px) {
  .tk-container--me {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 768px) {
  .tk-header__inner {
    gap: var(--tk-space-2);
    padding: 0 var(--tk-space-4);
  }

  .tk-header__city {
    margin-left: var(--tk-space-3);
  }

  .tk-nav {
    margin-left: 0;
  }

  .tk-nav__link {
    padding: 0 var(--tk-space-2);
  }

  .tk-brand__sub {
    display: none;
  }

  .tk-container {
    padding: 0 var(--tk-space-4);
  }
}
</style>
