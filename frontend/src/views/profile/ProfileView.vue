<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'

import type { AddTicketUserReq } from '@/api/types/user'

import AccountCard from './components/AccountCard.vue'
import AddTicketUserDialog from './components/AddTicketUserDialog.vue'
import RecentOrdersCard from './components/RecentOrdersCard.vue'
import TicketUsersPanel from './components/TicketUsersPanel.vue'
import { useProfile } from './composables/useProfile'

/** 新增失败提示统一文案，不回显后端错误码 */
const SAVE_FAILED_MESSAGE = '保存失败，请稍后重试'

const router = useRouter()

const {
  profile,
  profileFailed,
  orders,
  ordersFailed,
  ticketUsers,
  ticketUsersFailed,
  ticketDeleteError,
  loadProfile,
  loadOrders,
  loadTicketUsers,
  retryProfile,
  retryOrders,
  retryTicketUsers,
  deleteTicketUser,
  clearTicketDeleteError,
  addTicketUser,
} = useProfile()

const dialogVisible = ref(false)
const saving = ref(false)
const saveError = ref('')

onMounted(() => {
  void loadProfile()
  void loadOrders()
  void loadTicketUsers()
})

function goOrders(): void {
  void router.push('/orders')
}

/** 打开新增购票人弹窗，清空上一次失败提示 */
function openAddDialog(): void {
  saveError.value = ''
  dialogVisible.value = true
}

/** 提交新增购票人：成功后关闭弹窗并刷新列表，失败保留内容提示 */
async function submitTicketUser(body: AddTicketUserReq): Promise<void> {
  saving.value = true
  saveError.value = ''
  try {
    await addTicketUser(body)
    dialogVisible.value = false
  } catch {
    saveError.value = SAVE_FAILED_MESSAGE
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="profile">
    <h1 class="profile__title">我的信息</h1>

    <div class="profile__grid">
      <AccountCard :profile="profile" :failed="profileFailed" @retry="retryProfile" />
      <RecentOrdersCard
        :orders="orders"
        :failed="ordersFailed"
        @retry="retryOrders"
        @view-all="goOrders"
      />
    </div>

    <TicketUsersPanel
      :ticket-users="ticketUsers"
      :failed="ticketUsersFailed"
      :delete-error="ticketDeleteError"
      :self-name="profile?.relName ?? ''"
      @retry="retryTicketUsers"
      @add="openAddDialog"
      @delete="deleteTicketUser"
      @clear-delete-error="clearTicketDeleteError"
    />

    <AddTicketUserDialog
      v-model="dialogVisible"
      :saving="saving"
      :save-error="saveError"
      @save="submitTicketUser"
    />
  </section>
</template>

<style scoped lang="scss">
.profile {
  display: flex;
  flex-direction: column;
  gap: var(--tk-space-6);
}

.profile__title {
  margin: 0;
  color: var(--tk-color-text);
  font-size: var(--tk-font-xl);
  font-weight: 600;
}

.profile__grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--tk-space-6);
}

@media (max-width: 900px) {
  .profile__grid {
    grid-template-columns: 1fr;
  }
}
</style>
