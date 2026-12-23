<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { logout } from '@/api/user'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAuthStore } from '@/stores/auth'
import ChangePasswordDialog from '@/views/profile/components/ChangePasswordDialog.vue'
import { maskMobile } from '@/views/profile/utils/profileFormat'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

/** 身份区名称：资料昵称 → 登录昵称 → 用户标识 */
const displayName = computed(() => auth.profile?.name || auth.name || auth.userId || '')

/** 有资料手机号才展示脱敏号 */
const maskedMobile = computed(() => (auth.profile?.mobile ? maskMobile(auth.profile.mobile) : ''))

/** 头像地址：资料头像 → 登录头像 */
const avatarUrl = computed(() => auth.profile?.avatarUrl || auth.avatarUrl || '')

/** 首字兜底：真实姓名首字 → 显示名首字 → 品牌字 */
const avatarText = computed(
  () => auth.profile?.relName?.slice(0, 1) || displayName.value.slice(0, 1) || '票',
)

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
      <UserAvatar class="me-sidebar__avatar" :src="avatarUrl" :text="avatarText" />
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
  min-height: calc(100vh - var(--tk-header-height));
  padding: 30px var(--tk-space-6) 78px;
  background: var(--tk-color-bg);
  border-right: 1px solid var(--tk-color-border);
}

.me-sidebar__identity {
  display: flex;
  flex-direction: column;
  gap: 7px;
  align-items: center;
  padding-bottom: 22px;
  border-bottom: 1px solid var(--tk-color-border);
}

.me-sidebar__avatar {
  width: 64px;
  height: 64px;
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-modal-title);
  font-weight: 900;
}

.me-sidebar__user {
  display: flex;
  flex-direction: column;
  gap: 0;
  align-items: center;
  max-width: 100%;
}

.me-sidebar__name {
  max-width: 100%;
  margin-top: 4px;
  overflow: hidden;
  color: var(--tk-color-text);
  font-size: var(--tk-font-card-title);
  font-weight: 600;
  line-height: 22px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.me-sidebar__mobile {
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
  letter-spacing: 0.5px;
}

.me-sidebar__nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-top: 18px;
}

.me-sidebar__link {
  display: flex;
  align-items: center;
  height: 40px;
  padding: 0 14px;
  color: var(--tk-color-text-secondary);
  font-size: var(--tk-font-chip);
  font-weight: 500;
  text-decoration: none;
  border-radius: var(--tk-radius-sm);
  transition:
    background-color 0.16s ease,
    color 0.16s ease;

  &:hover {
    color: var(--tk-color-text);
    background: var(--tk-color-hover-veil);
  }

  &.is-active {
    color: var(--tk-color-paper);
    font-weight: 500;
    background: var(--tk-color-ink);

    &:hover {
      color: var(--tk-color-paper);
      background: var(--tk-color-ink);
    }
  }
}

.me-sidebar__footer {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: auto;
  padding-top: 14px;
  border-top: 1px solid var(--tk-color-border);
}

.me-sidebar__action {
  display: flex;
  align-items: center;
  height: 36px;
  padding: 0 14px;
  color: var(--tk-color-text-secondary);
  font-family: inherit;
  font-size: var(--tk-font-chip);
  font-weight: 500;
  text-align: left;
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
  transition:
    background-color 0.16s ease,
    color 0.16s ease;

  &:hover {
    color: var(--tk-color-text);
    background: var(--tk-color-hover-veil);
  }

  &.is-danger {
    color: var(--tk-color-danger);

    &:hover {
      color: var(--tk-color-danger);
      background: var(--tk-color-danger-soft);
    }
  }
}

@media (max-width: 900px) {
  .me-sidebar {
    flex-direction: row;
    gap: var(--tk-space-4);
    align-items: center;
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
    padding-top: 0;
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
    height: 32px;
    padding: 0 var(--tk-space-3);
  }
}
</style>
