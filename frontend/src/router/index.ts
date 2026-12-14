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
        },
        {
          path: 'programs/:programId',
          name: 'program-detail',
          component: () => import('@/views/program/ProgramDetailView.vue'),
        },
        {
          path: 'search',
          name: 'search',
          component: () => import('@/views/search/SearchView.vue'),
        },
        {
          path: 'orders',
          name: 'orders',
          component: () => import('@/views/order/OrderListView.vue'),
          meta: { requiresAuth: true, meSidebar: true },
        },
        {
          path: 'profile',
          name: 'profile',
          component: () => import('@/views/profile/ProfileView.vue'),
          meta: { requiresAuth: true, meSidebar: true },
        },
        {
          path: 'favorites',
          name: 'favorites',
          component: () => import('@/views/favorite/FavoriteListView.vue'),
          meta: { requiresAuth: true, meSidebar: true },
        },
        {
          // 支付发起跳板：调起支付后以 payUrl 跳转第三方支付页
          path: 'pay/:orderNo',
          name: 'pay',
          component: () => import('@/views/order/OrderPlaceholderView.vue'),
        },
        {
          // 确认订单：承接节目详情交接的 programId 与 ticketCategoryId
          path: 'orders/confirm',
          name: 'order-confirm',
          component: () => import('@/views/order/OrderConfirmView.vue'),
          meta: { requiresAuth: true },
        },
        {
          path: 'orders/:orderNo',
          name: 'order-detail',
          component: () => import('@/views/order/OrderDetailView.vue'),
          meta: { requiresAuth: true },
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

// 前置守卫：未登录访问受保护路由时改道首页、唤起弹窗并记录目标路径；
// 改道而非 return false，确保首次直达时布局仍挂载，弹窗才能展示
router.beforeEach((to) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isLoggedIn) {
    openLoginModal(to.fullPath)
    return { path: '/' }
  }
  return true
})

export default router
