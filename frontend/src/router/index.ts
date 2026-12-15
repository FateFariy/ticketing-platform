import { createRouter, createWebHistory } from 'vue-router'

import AppLayout from '@/layouts/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'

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

// 前置守卫：未登录访问受保护路由时提示「请先登录」，不唤起登录弹窗；
// 站内导航取消即可停留原页，首次直达无当前页可停留则改道首页，避免布局未挂载出现空白
router.beforeEach((to, from) => {
  const auth = useAuthStore()
  if (to.meta.requiresAuth && !auth.isLoggedIn) {
    ElMessage.info('请先登录')
    return from.matched.length === 0 ? { path: '/' } : false
  }
  return true
})

export default router
