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
          // 受保护路由示例：未登录时由守卫唤起弹窗，用于验证访问控制链路
          path: 'protected',
          name: 'protected-example',
          component: () => import('@/views/ExampleView.vue'),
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
