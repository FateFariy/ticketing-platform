<script setup lang="ts">
import { ref, watch } from 'vue'

interface Props {
  /** 头像地址，非空时优先展示图片 */
  src: string
  /** 图片缺失或加载失败时的首字兜底文案 */
  text: string
}

const props = defineProps<Props>()

/** 图片加载失败时切换为首字兜底 */
const failed = ref(false)

/** 头像地址变化时重置加载失败标记，避免换头像后仍停留在首字 */
watch(
  () => props.src,
  () => {
    failed.value = false
  },
)
</script>

<template>
  <span class="user-avatar" aria-hidden="true">
    <img v-if="src && !failed" class="user-avatar__img" :src="src" alt="" @error="failed = true" />
    <template v-else>{{ text }}</template>
  </span>
</template>

<style scoped lang="scss">
.user-avatar {
  display: grid;
  flex: none;
  place-items: center;
  overflow: hidden;
  color: var(--tk-color-paper);
  background: var(--tk-color-ink);
  border-radius: 50%;
}

.user-avatar__img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
