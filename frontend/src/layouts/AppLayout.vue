<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

import CitySelector from '@/components/city/CitySelector.vue'
import LoginModal from '@/components/LoginModal.vue'
import { useAuthStore } from '@/stores/auth'
import { open as openLoginModal } from '@/stores/loginModal'

const auth = useAuthStore()

/** 已登录时只读展示的标识，优先用昵称，缺失时回落到用户标识 */
const userLabel = computed(() => auth.profile?.name ?? auth.userId ?? '')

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
          <CitySelector />
          <nav class="tk-nav">
            <RouterLink class="tk-nav__link is-active" to="/">首页</RouterLink>
            <RouterLink class="tk-nav__link" to="/assistant">AI 助手</RouterLink>
          </nav>
        </div>

        <div class="tk-header__right">
          <span v-if="auth.isLoggedIn" class="tk-user" :title="userLabel">{{ userLabel }}</span>
          <button v-else class="tk-login" type="button" @click="handleLoginClick">登录</button>
        </div>
      </div>
    </header>

    <main class="tk-main">
      <div class="tk-container">
        <router-view />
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
      bottom: 0;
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

.tk-user {
  max-width: 160px;
  overflow: hidden;
  font-size: var(--tk-font-sm);
  color: var(--tk-color-text-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tk-main {
  padding: var(--tk-space-6) 0;
}

.tk-container {
  max-width: var(--tk-content-max-width);
  margin: 0 auto;
  padding: 0 var(--tk-space-6);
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
