import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../features/auth/store'
import { ElMessage } from 'element-plus'
import { guard } from './guard'
import AdminLayout from '../layouts/AdminLayout.vue'
import { pageLoadError } from './page-error'

export const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/login',
      name: 'login',
      component: () => import('../features/auth/pages/LoginPage.vue'),
      meta: { public: true },
    },
    {
      path: '/forbidden',
      name: 'forbidden',
      component: AdminLayout,
      meta: { requiresAuth: true },
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'workspace',
      component: AdminLayout,
      meta: { requiresAuth: true },
    },
  ],
  scrollBehavior: () => ({ top: 0 }),
})

router.beforeEach((to) =>
  guard(to, useAuthStore(), (message) => ElMessage.error(message)),
)
router.onError(pageLoadError)
