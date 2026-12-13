<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import { logout } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import ChangePasswordDialog from '@/views/profile/components/ChangePasswordDialog.vue'

/** 菜单命令与展示文案 */
const MENU_ITEMS = [
  { command: 'orders', label: '我的订单' },
  { command: 'favorites', label: '我的收藏' },
  { command: 'profile', label: '我的信息' },
  { command: 'password', label: '修改密码' },
  { command: 'logout', label: '退出登录' },
] as const

type MenuCommand = (typeof MENU_ITEMS)[number]['command']

const auth = useAuthStore()
const router = useRouter()

/** 修改密码弹窗显隐，由本组件自持 */
const passwordDialogVisible = ref(false)

/** 头像图片加载失败时切换为首字兜底 */
const avatarFailed = ref(false)

/** 展示名称：资料昵称 → 登录昵称 → 用户标识 */
const displayName = computed(() => auth.profile?.name || auth.name || auth.userId || '')

/** 头像地址：资料头像 → 登录头像 */
const avatarUrl = computed(() => auth.profile?.avatarUrl || auth.avatarUrl || '')

/** 首字兜底：名称首字 → 用户标识首字 → 品牌字 */
const avatarText = computed(() => displayName.value.slice(0, 1) || '票')

/** 头像地址变化时重置加载失败标记，避免换头像后仍停留在首字 */
watch(avatarUrl, () => {
  avatarFailed.value = false
})

/** 修改密码在当前页面唤起弹窗，不改路由 */
async function handleCommand(command: MenuCommand): Promise<void> {
  switch (command) {
    case 'orders':
    case 'favorites':
    case 'profile':
      await router.push(`/${command}`)
      break
    case 'password':
      passwordDialogVisible.value = true
      break
    case 'logout':
      try {
        await logout()
      } catch {
        // logout 的 finally 已清理本地登录态，此处只负责跳转
      }
      await router.replace('/')
      break
  }
}
</script>

<template>
  <el-dropdown trigger="click" placement="bottom-end" popper-class="tk-user-menu-popper" @command="handleCommand">
    <button class="tk-user-menu__trigger" type="button" aria-label="用户菜单">
      <span class="tk-user-menu__avatar" aria-hidden="true">
        <img
          v-if="avatarUrl && !avatarFailed"
          class="tk-user-menu__avatar-img"
          :src="avatarUrl"
          alt=""
          @error="avatarFailed = true"
        />
        <template v-else>{{ avatarText }}</template>
      </span>
      <span class="tk-user-menu__name">{{ displayName }}</span>
      <span class="tk-user-menu__caret" aria-hidden="true">▾</span>
    </button>

    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item
          v-for="item in MENU_ITEMS"
          :key="item.command"
          :command="item.command"
          :divided="item.command === 'logout'"
        >
          {{ item.label }}
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>

  <ChangePasswordDialog v-model="passwordDialogVisible" />
</template>

<style scoped lang="scss">
.tk-user-menu__trigger {
  display: flex;
  align-items: center;
  gap: var(--tk-space-2);
  padding: var(--tk-space-1) var(--tk-space-2);
  font-family: inherit;
  cursor: pointer;
  background: none;
  border: 0;
  border-radius: var(--tk-radius-sm);

  &:hover,
  &:focus-visible {
    background: var(--tk-color-bg);
  }
}

.tk-user-menu__avatar {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  overflow: hidden;
  color: var(--tk-color-accent);
  font-size: var(--tk-font-sm);
  font-weight: 700;
  background: var(--tk-color-selected-soft);
  border-radius: 50%;
}

.tk-user-menu__avatar-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.tk-user-menu__name {
  max-width: 160px;
  overflow: hidden;
  color: var(--tk-color-text);
  font-size: var(--tk-font-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tk-user-menu__caret {
  color: var(--tk-color-text-secondary);
  font-size: 10px;
}
</style>

<style lang="scss">
.tk-user-menu-popper.el-dropdown__popper {
  max-width: min(240px, calc(100vw - var(--tk-space-8)));
  background: var(--tk-color-panel);
  border: 1px solid var(--tk-color-border);
  border-radius: var(--tk-radius-md);
  box-shadow: var(--tk-shadow-panel);

  .el-dropdown-menu__item {
    color: var(--tk-color-text-secondary);
    font-size: var(--tk-font-sm);

    &:not(.is-disabled):hover {
      color: var(--tk-color-primary);
      background: var(--tk-color-bg);
    }
  }
}
</style>
