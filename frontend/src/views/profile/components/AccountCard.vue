<script setup lang="ts">
import { computed } from 'vue'

import type { UserProfile } from '@/api/types/user'

import { genderLabel, maskIdNumber, maskMobile } from '../utils/profileFormat'

interface Props {
  profile: UserProfile | null
  failed: boolean
}

const props = defineProps<Props>()

/** 头像取名称首字，与侧栏一致：昵称优先、回落用户标识，缺失时用品牌字占位 */
const avatarText = computed(
  () => (props.profile?.name || props.profile?.userId || '').slice(0, 1) || '票',
)

const emit = defineEmits<{
  retry: []
}>()
</script>

<template>
  <section class="account-card" aria-labelledby="account-title">
    <div class="account-card__head">
      <h2 id="account-title" class="account-card__title">账号资料</h2>
    </div>

    <div v-if="failed" class="account-card__state">
      <span>加载失败，请稍后重试</span>
      <button type="button" class="account-card__retry" @click="emit('retry')">重试</button>
    </div>

    <template v-else-if="profile">
      <div class="account-card__identity">
        <span class="account-card__avatar" aria-hidden="true">{{ avatarText }}</span>
        <div class="account-card__names">
          <p class="account-card__name">{{ profile.name }}</p>
          <p class="account-card__sub">{{ maskMobile(profile.mobile) }}</p>
        </div>
      </div>

      <dl class="account-card__kv">
        <div class="account-card__row">
          <dt class="account-card__key">姓名</dt>
          <dd class="account-card__value">{{ profile.relName }}</dd>
        </div>
        <div class="account-card__row">
          <dt class="account-card__key">性别</dt>
          <dd class="account-card__value">{{ genderLabel(profile.gender) }}</dd>
        </div>
        <div class="account-card__row">
          <dt class="account-card__key">证件</dt>
          <dd class="account-card__value">{{ maskIdNumber(profile.idNumber) }}</dd>
        </div>
        <div class="account-card__row">
          <dt class="account-card__key">地址</dt>
          <dd class="account-card__value">{{ profile.address }}</dd>
        </div>
      </dl>
    </template>
  </section>
</template>

<style scoped lang="scss">
.account-card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--tk-color-panel);
  border-radius: var(--tk-radius-md);
}

.account-card__head {
  padding: var(--tk-space-5) var(--tk-space-6) 0;
}

.account-card__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-md);
  font-weight: 600;
}

.account-card__identity {
  display: flex;
  gap: var(--tk-space-4);
  align-items: center;
  padding: var(--tk-space-4) var(--tk-space-6) 0;
}

.account-card__avatar {
  display: grid;
  flex: none;
  width: 56px;
  height: 56px;
  color: var(--tk-color-primary);
  font-size: var(--tk-font-lg);
  font-weight: 600;
  background: var(--tk-color-selected-soft);
  border-radius: 999px;
  place-items: center;
}

.account-card__names {
  min-width: 0;
}

.account-card__name {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-lg);
  font-weight: 600;
}

.account-card__sub {
  margin: var(--tk-space-1) 0 0;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
  font-variant-numeric: tabular-nums;
}

.account-card__state {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-3);
  align-items: center;
  justify-content: center;
  padding: var(--tk-space-8) var(--tk-space-6);
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-sm);
}

.account-card__retry {
  padding: var(--tk-space-2) var(--tk-space-4);
  color: var(--tk-color-on-primary);
  font-family: inherit;
  font-size: var(--tk-font-xs);
  background: var(--tk-color-primary);
  border: none;
  border-radius: var(--tk-radius-sm);
  cursor: pointer;
}

.account-card__kv {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--tk-space-3);
  margin: var(--tk-space-4) var(--tk-space-6) var(--tk-space-5);
  padding-top: var(--tk-space-3);
  border-top: 1px solid var(--tk-color-divider);
}

.account-card__row {
  display: flex;
  gap: var(--tk-space-4);
  align-items: baseline;
  justify-content: space-between;
  font-size: var(--tk-font-sm);
  line-height: 20px;
}

.account-card__key {
  flex: none;
  color: var(--tk-color-text-muted);
  font-size: var(--tk-font-xs);
}

.account-card__value {
  margin: 0;
  overflow: hidden;
  color: var(--tk-color-text);
  font-weight: 500;
  font-variant-numeric: tabular-nums;
  text-align: right;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
