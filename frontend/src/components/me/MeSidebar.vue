<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { logout } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import ChangePasswordDialog from '@/views/profile/components/ChangePasswordDialog.vue'
import { maskMobile } from '@/views/profile/utils/profileFormat'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

/** 身份区名称：昵称优先，缺失时回落到用户标识 */
const displayName = computed(() => auth.profile?.name || auth.userId || '')

/** 昵称可用时才展示脱敏手机号，避免资料缺失时拼出无效号码 */
const maskedMobile = computed(() => (auth.profile?.name ? maskMobile(auth.profile.mobile) : ''))

/** 头像取名称首字，名称为空时用品牌字占位 */
const avatarText = computed(() => displayName.value.slice(0, 1) || '票')

/** 个人中心三项导航 */
const navItems = [
  { path: '/orders', label: '我的订单' },
  { path: '/favorites', label: '我的收藏' },
  { path: '/profile', label: '我的信息' },
] as const

/** 修改密码弹窗显隐 */
const passwordDialogVisible = ref(false)

/** 退出登录：请求失败时封装已清理本地登录态，仍需回到首页 */
async function handleLogout(): Promise<void> {
  try {
    await logout()
  } catch {
    // 清理由 logout 的 finally 完成，此处只负责跳转
  }
  await router.replace('/')
}
</script>

<template>
  <aside class="me-sidebar" aria-label="个人中心">
    <div class="me-sidebar__identity">
      <span class="me-sidebar__avatar" aria-hidden="true">{{ avatarText }}</span>
      <div class="me-sidebar__user">
        <span class="me-sidebar__name">{{ displayName }}</span>
        <span v-if="maskedMobile" class="me-sidebar__mobile">{{ maskedMobile }}</span>
      </div>
    </div>

    <nav class="me-sidebar__nav" aria-label="个人中心导航">
      <RouterLink
        v-for="item in navItems"
        :key="item.path"
        class="me-sidebar__link"
        :class="{ 'is-active': route.path === item.path }"
        :to="item.path"
      >
        {{ item.label }}
      </RouterLink>
    </nav>

    <div class="me-sidebar__footer">
      <button class="me-sidebar__action" type="button" @click="passwordDialogVisible = true">
        修改密码
      </button>
      <button class="me-sidebar__action is-danger" type="button" @click="handleLogout">
        退出登录
      </button>
    </div>

    <ChangePasswordDialog v-model="passwordDialogVisible" />
  </aside>
</template>

<style scoped lang="scss">
.me-sidebar {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
  min-height: calc(100vh - var(--tk-header-height));
  padding: var(--tk-space-6) var(--tk-space-4);
  background: var(--tk-color-panel);
  border-right: 1px solid var(--tk-color-border);
}

.me-sidebar__identity {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-2);
  padding-bottom: var(--tk-space-6);
  border-bottom: 1px solid var(--tk-color-border);
}

.me-sidebar__avatar {
  display: grid;
  place-items: center;
  width: 64px;
  height: 64px;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-xl);
  font-weight: 600;
  background: var(--tk-color-selected-soft);
  border-radius: 50%;
}

.me-sidebar__user {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--tk-space-1);
  max-width: 100%;
}

.me-sidebar__name {
  max-width: 100%;
  overflow: hidden;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.me-sidebar__mobile {
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
}

.me-sidebar__nav {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-1);
}

.me-sidebar__link {
  display: flex;
  align-items: center;
  height: 40px;
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-sm);
  font-weight: 500;
  text-decoration: none;
  border-radius: var(--tk-radius-sm);
  transition:
    background-color 160ms ease,
    color 160ms ease;

  &:hover {
    color: var(--tk-color-primary);
    background: var(--tk-color-bg);
  }

  &.is-active {
    color: var(--tk-color-primary);
    font-weight: 600;
    background: var(--tk-color-selected-soft);
  }
}

.me-sidebar__footer {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-1);
  margin-top: auto;
  padding-top: var(--tk-space-4);
  border-top: 1px solid var(--tk-color-border);
}

.me-sidebar__action {
  height: 32px;
  padding: 0 var(--tk-space-4);
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-sm);
  text-align: left;
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;

  &:hover {
    color: var(--tk-color-primary);
    background: var(--tk-color-bg);
  }

  &.is-danger {
    color: var(--tk-color-danger);

    &:hover {
      background: var(--tk-color-danger-soft);
    }
  }
}

@media (max-width: 900px) {
  .me-sidebar {
    flex-direction: row;
    align-items: center;
    gap: var(--tk-space-4);
    min-height: 0;
    padding: var(--tk-space-2) var(--tk-space-4);
    border-right: 0;
    border-bottom: 1px solid var(--tk-color-border);
  }

  .me-sidebar__identity {
    display: none;
  }

  .me-sidebar__nav {
    flex-direction: row;
    flex-wrap: wrap;
    gap: var(--tk-space-1);
  }

  .me-sidebar__link {
    height: 32px;
    padding: 0 var(--tk-space-3);
  }

  .me-sidebar__footer {
    flex-direction: row;
    gap: var(--tk-space-2);
    margin-top: 0;
    padding-top: 0;
    border-top: 0;
  }

  .me-sidebar__action {
    width: auto;
    height: 32px;
    padding: 0 var(--tk-space-3);
    text-align: center;
  }
}
</style>
