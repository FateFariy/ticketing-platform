<script lang="ts" setup>
import {Star, StarFilled} from '@element-plus/icons-vue'
import {onUnmounted} from 'vue'

import {useFavoriteToggle} from '@/composables/useFavoriteToggle'
import {useAuthStore} from '@/stores/auth'
import {open as openLoginModal} from '@/stores/loginModal'
import {addFavorite, deleteFavorite} from '@/api/user'

/** 视觉变体：带文字按钮、纯图标按钮、深墨底文字链接 */
type FavoriteVariant = 'button' | 'icon' | 'text'

interface Props {
  programId: string
  initialFavorite?: boolean
  variant?: FavoriteVariant
  /** 纯图标变体的无障碍名称补充（如节目标题） */
  label?: string
}

const props = withDefaults(defineProps<Props>(), {
  initialFavorite: false,
  variant: 'button',
  label: '',
})

const emit = defineEmits<{
  optimistic: [favorited: boolean, programId: string]
  change: [favorited: boolean, programId: string]
}>()

const auth = useAuthStore()
const {favorited, pending, error, toggle, dispose} = useFavoriteToggle({
  programId: props.programId,
  initialFavorite: () => props.initialFavorite,
  deps: {
    isLoggedIn: () => auth.isLoggedIn,
    openLoginModal,
    addFavorite,
    deleteFavorite,
  },
  onOptimistic: (next, programId) => {
    emit('optimistic', next, programId)
  },
  onSettled: (finalFavorite, programId) => {
    emit('change', finalFavorite, programId)
  },
})

onUnmounted(dispose)
</script>

<template>
  <span :class="`favorite-button--${props.variant}`" class="favorite-button">
    <el-button
      v-if="props.variant === 'button'"
      :aria-pressed="favorited ? 'true' : 'false'"
      :class="{ 'is-active': favorited }"
      :disabled="pending"
      class="favorite-button__control favorite-button__control--button"
      @click="toggle"
    >
      <el-icon aria-hidden="true" class="favorite-button__icon">
        <component :is="favorited ? StarFilled : Star"/>
      </el-icon>
      <slot :favorited="favorited">{{ favorited ? '已收藏' : '收藏' }}</slot>
    </el-button>

    <el-button
      v-else-if="props.variant === 'icon'"
      :aria-label="favorited ? `已收藏 ${props.label}` : `收藏 ${props.label}`"
      :class="{ 'is-active': favorited }"
      :disabled="pending"
      :title="favorited ? '已收藏' : '收藏'"
      class="favorite-button__control favorite-button__control--icon"
      @click.stop.prevent="toggle"
    >
      <el-icon aria-hidden="true" class="favorite-button__icon">
        <component :is="favorited ? StarFilled : Star"/>
      </el-icon>
    </el-button>

    <el-button
      v-else
      :disabled="pending"
      class="favorite-button__control favorite-button__control--text"
      link
      @click.stop.prevent="toggle"
    >
      <slot :favorited="favorited">取消收藏</slot>
    </el-button>

    <span v-if="error" class="favorite-button__error" role="status">操作失败，请稍后重试</span>
  </span>
</template>

<style lang="scss" scoped>
.favorite-button {
  position: relative;
  display: inline-flex;
  gap: var(--tk-space-2);
  align-items: center;
}

.favorite-button__control {
  color: var(--tk-color-ink-2);
  background: none;
  border: none;
  transition: color 0.16s;

  &:focus-visible {
    outline: 2px solid var(--tk-color-primary);
    outline-offset: 2px;
  }

  &:disabled {
    cursor: progress;
    opacity: 0.65;
  }
}

.favorite-button__control--button {
  flex: none;
  gap: var(--tk-space-2);
  height: var(--tk-control-height);
  padding: 0 var(--tk-space-2);
  font-size: var(--tk-font-sm);
  font-weight: 500;

  .favorite-button__icon {
    font-size: var(--tk-font-lg);
  }

  &:hover:not(:disabled),
  &.is-active {
    color: var(--tk-color-primary);
  }
}

.favorite-button__control--icon {
  position: relative;
  z-index: 2;
  flex: none;
  padding: var(--tk-space-1);
  color: var(--tk-assistant-muted);
  border-radius: var(--tk-radius-tag);

  .favorite-button__icon {
    font-size: var(--tk-font-sm);
  }

  &:hover:not(:disabled),
  &.is-active {
    color: var(--tk-assistant-accent);
  }

  &:focus-visible {
    outline-color: var(--tk-assistant-accent);
  }

  &:disabled {
    cursor: default;
  }
}

.favorite-button__control--text {
  flex: none;
  padding: 0 0 var(--tk-space-1);
  color: var(--tk-color-acid);
  font-size: var(--tk-font-xs);
  font-weight: 500;
  white-space: nowrap;
  border: 0;
  border-bottom: 1px solid var(--tk-color-acid-underline);
  border-radius: 0;

  &:hover:not(:disabled) {
    color: var(--tk-color-on-night);
    background: none;
  }
}

.favorite-button__error {
  color: var(--tk-color-danger);
  font-size: var(--tk-font-xs);
  line-height: 1.4;
  white-space: nowrap;
}

.favorite-button--icon .favorite-button__error {
  order: -1;
  color: var(--tk-color-danger);
  font-size: var(--tk-font-badge);
}

.favorite-button--text .favorite-button__error {
  position: absolute;
  right: 0;
  bottom: calc(100% + var(--tk-space-1));
  padding: var(--tk-space-1) var(--tk-space-2);
  color: var(--tk-color-on-night-danger);
  font-size: var(--tk-font-badge);
  background: var(--tk-color-night);
  border-radius: var(--tk-radius-tag);
}

@media (prefers-reduced-motion: reduce) {
  .favorite-button__control {
    transition: none;
  }
}
</style>
