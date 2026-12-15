<script setup lang="ts">
import { Picture } from '@element-plus/icons-vue'
import { ref, watch } from 'vue'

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

const showingFallback = ref(true)

watch(
  () => props.src,
  () => setFallback(true),
)

function setFallback(value: boolean): void {
  if (showingFallback.value === value) return
  showingFallback.value = value
  emit('fallbackChange', value)
}
</script>

<template>
  <el-image
    class="image-with-fallback"
    :src="src"
    :alt="alt"
    :fit="fit"
    :loading="loading"
    @load="setFallback(false)"
    @error="setFallback(true)"
  >
    <template #placeholder>
      <div class="image-with-fallback__fallback" aria-hidden="true">
        <el-icon :size="fallbackIconSize"><Picture /></el-icon>
        <span>暂无图片</span>
      </div>
    </template>
    <template #error>
      <div class="image-with-fallback__fallback" aria-hidden="true">
        <el-icon :size="fallbackIconSize"><Picture /></el-icon>
        <span>暂无图片</span>
      </div>
    </template>
  </el-image>
</template>

<style scoped lang="scss">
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
</style>
