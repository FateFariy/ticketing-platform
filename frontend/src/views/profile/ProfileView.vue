<script lang="ts" setup>
import {onMounted, ref} from 'vue'

import type {AddTicketUserReq} from '@/api/types/user'

import AccountCard from './components/AccountCard.vue'
import AddTicketUserDialog from './components/AddTicketUserDialog.vue'
import RecentOrdersCard from './components/RecentOrdersCard.vue'
import TicketUsersPanel from './components/TicketUsersPanel.vue'
import {useProfile} from './composables/useProfile'

/** 新增失败提示统一文案，不回显后端错误码 */
const SAVE_FAILED_MESSAGE = '保存失败，请稍后重试'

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
    <div class="profile__head">
      <h1 class="profile__title">我的信息</h1>
      <div class="profile__kicker">My Account</div>
    </div>

    <div class="profile__grid">
      <AccountCard :failed="profileFailed" :profile="profile" @retry="retryProfile"/>
      <RecentOrdersCard :failed="ordersFailed" :orders="orders" @retry="retryOrders"/>
    </div>

    <TicketUsersPanel
      :delete-error="ticketDeleteError"
      :failed="ticketUsersFailed"
      :self-name="profile?.relName ?? ''"
      :ticket-users="ticketUsers"
      @add="openAddDialog"
      @delete="deleteTicketUser"
      @retry="retryTicketUsers"
      @clear-delete-error="clearTicketDeleteError"
    />

    <AddTicketUserDialog
      v-model="dialogVisible"
      :save-error="saveError"
      :saving="saving"
      @save="submitTicketUser"
    />
  </section>
</template>

<style lang="scss" scoped>
.profile {
  display: flex;
  flex-direction: column;
}

.profile__head {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;
}

.profile__title {
  margin: 0;
  color: var(--tk-color-text);
  font-family: var(--tk-font-serif);
  font-size: var(--tk-font-page-title);
  font-weight: 900;
  line-height: 1.25;
  letter-spacing: 1px;
}

.profile__kicker {
  display: flex;
  gap: 10px;
  align-items: center;
  color: var(--tk-color-text-muted);
  font-family: var(--tk-font-num);
  font-size: var(--tk-font-badge);
  letter-spacing: 2.4px;
  text-transform: uppercase;

  &::before {
    flex: none;
    width: 8px;
    height: 8px;
    content: '';
    background: var(--tk-color-primary);
  }
}

.profile__grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--tk-space-6);
  min-height: 320px;
  margin-top: 22px;
}

@media (max-width: 900px) {
  .profile__grid {
    grid-template-columns: 1fr;
  }
}
</style>
