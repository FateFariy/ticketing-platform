import { createRouter, createWebHistory } from 'vue-router'

import AppLayout from '@/layouts/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'
import { open as openLoginModal } from '@/stores/loginModal'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      component: AppLayout,
      children: [
        {
          path: '',
          name: 'home',
          component: () => import('@/views/home/HomeView.vue'),
          meta: { title: '首页' },
        },
        {
          path: 'programs/:programId',
          name: 'program-detail',
          component: () => import('@/views/program/ProgramDetailView.vue'),
          meta: { title: '演出详情' },
        },
        {
          path: 'search',
          name: 'search',
          component: () => import('@/views/search/SearchView.vue'),
          meta: { title: '演出检索' },
        },
        {
          path: 'assistant',
          name: 'assistant',
          component: () => import('@/views/assistant/AssistantView.vue'),
          meta: { title: 'AI 助手', requiresAuth: true },
        },
        {
          path: 'orders',
          name: 'orders',
          component: () => import('@/views/order/OrderListView.vue'),
          meta: { title: '我的订单', requiresAuth: true, meSidebar: true },
        },
        {
          path: 'profile',
          name: 'profile',
          component: () => import('@/views/profile/ProfileView.vue'),
          meta: { title: '我的信息', requiresAuth: true, meSidebar: true },
        },
        {
          path: 'favorites',
          name: 'favorites',
          component: () => import('@/views/favorite/FavoriteListView.vue'),
          meta: { title: '我的收藏', requiresAuth: true, meSidebar: true },
        },
        {
          // 支付发起跳板：调起支付后以 payUrl 跳转第三方支付页
          path: 'pay/:orderNo',
          name: 'pay',
          component: () => import('@/views/order/OrderPlaceholderView.vue'),
          meta: { title: '支付中' },
        },
        {
          // 确认订单：承接节目详情交接的 programId 与 ticketCategoryId
          path: 'orders/confirm',
          name: 'order-confirm',
          component: () => import('@/views/order/OrderConfirmView.vue'),
          meta: { title: '确认订单', requiresAuth: true },
        },
        {
          path: 'orders/:orderNo',
          name: 'order-detail',
          component: () => import('@/views/order/OrderDetailView.vue'),
          meta: { title: '订单详情', requiresAuth: true },
        },
      ],
    },
    {
      // 未知路径统一回首页，避免骨架期出现空白页
      path: '/:pathMatch(.*)*',
      redirect: '/',
    },
  ],
})

// 前置守卫：未登录访问受保护路由时唤起全局登录弹窗并记录来源路径；
// 站内导航取消即可停留原页，首次直达无当前页可停留则改道首页，避免布局未挂载出现空白
router.beforeEach((to, from) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isLoggedIn) {
    openLoginModal(to.fullPath)
    return from.matched.length === 0 ? { path: '/' } : false
  }
  return true
})

// 统一在路由层设置标签页标题；节目详情加载完成后由页面覆盖为节目名
router.afterEach((to) => {
  const title = typeof to.meta.title === 'string' ? to.meta.title : '首页'
  document.title = `${title} - 聚票`
})

export default router
