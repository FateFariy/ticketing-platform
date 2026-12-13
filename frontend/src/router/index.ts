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
          // 支付与详情目标路径先注册占位，避免被兜底路由重定向回首页
          path: 'checkout/:orderNo',
          name: 'checkout',
          component: () => import('@/views/order/OrderPlaceholderView.vue'),
        },
        {
          path: 'orders/:orderNo',
          name: 'order-detail',
          component: () => import('@/views/order/OrderPlaceholderView.vue'),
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
