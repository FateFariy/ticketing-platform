<script lang="ts" setup>
import {Picture} from '@element-plus/icons-vue'
import {computed, ref, watch} from 'vue'

interface Props {
  /** 为空时由占位内容占满整个填充框 */
  src: string
  alt?: string
  fit?: 'cover' | 'contain' | 'fill' | 'none' | 'scale-down'
  loading?: 'lazy' | 'eager'
  /** 占位图标尺寸，小尺寸缩略图可调小 */
  fallbackIconSize?: string
}

const props = withDefaults(defineProps<Props>(), {
  alt: '',
  fit: 'cover',
  loading: 'lazy',
  fallbackIconSize: '24px',
})

const emit = defineEmits<{
  /** 占位态变化：true 表示加载中、加载失败或无图 */
  fallbackChange: [showing: boolean]
}>()

type ImageState = 'loading' | 'loaded' | 'error' | 'empty'

const state = ref<ImageState>(props.src ? 'loading' : 'empty')
const showingFallback = ref(true)
const fallbackText = computed(() => (state.value === 'error' ? '图片加载失败' : '暂无图片'))

watch(
  () => props.src,
  (src) => {
    state.value = src ? 'loading' : 'empty'
    setFallback(true)
  },
)

function handleLoad(): void {
  state.value = 'loaded'
  setFallback(false)
}

function handleError(): void {
  state.value = 'error'
  setFallback(true)
}

function setFallback(value: boolean): void {
  if (showingFallback.value === value) return
  showingFallback.value = value
  emit('fallbackChange', value)
}
</script>

<template>
  <el-image
    :alt="alt"
    :fit="fit"
    :loading="loading"
    :src="src"
    class="image-with-fallback"
    @error="handleError"
    @load="handleLoad"
  >
    <template #placeholder>
      <div
        v-if="state === 'loading'"
        aria-busy="true"
        class="image-with-fallback__loading"
        role="status"
      >
        <span class="image-with-fallback__sr-only">图片加载中</span>
      </div>
      <div v-else class="image-with-fallback__fallback" role="status">
        <el-icon :size="fallbackIconSize" aria-hidden="true">
          <Picture/>
        </el-icon>
        <span>{{ fallbackText }}</span>
      </div>
    </template>
    <template #error>
      <div class="image-with-fallback__fallback" role="status">
        <el-icon :size="fallbackIconSize" aria-hidden="true">
          <Picture/>
        </el-icon>
        <span>{{ fallbackText }}</span>
      </div>
    </template>
  </el-image>
</template>

<style lang="scss" scoped>
.image-with-fallback {
  position: relative;
  display: block;
  width: 100%;
  height: 100%;

  :deep(.el-image__inner) {
    display: block;
    width: 100%;
    height: 100%;
  }
}

.image-with-fallback__loading {
  position: absolute;
  inset: 0;
  overflow: hidden;
  background: var(--tk-color-divider);

  &::after {
    position: absolute;
    inset: 0;
    content: '';
    background: linear-gradient(90deg, transparent, var(--tk-color-panel), transparent);
    animation: image-with-fallback-shimmer 1.4s ease-in-out infinite;
    transform: translateX(-100%);
  }
}

@keyframes image-with-fallback-shimmer {
  to {
    transform: translateX(100%);
  }
}

.image-with-fallback__fallback {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: var(--tk-space-2);
  color: inherit;
  font-size: var(--tk-font-xs);
}

.image-with-fallback__sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
  border: 0;
}

@media (prefers-reduced-motion: reduce) {
  .image-with-fallback__loading::after {
    animation: none;
  }
}
</style>
