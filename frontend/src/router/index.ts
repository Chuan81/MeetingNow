import { createRouter, createWebHistory } from 'vue-router'
import { useUserStore } from '../store/user'
import Auth from '../views/Auth.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: Auth },
    { path: '/register', component: Auth, props: { register: true } },
    { path: '/rooms', component: () => import('../views/RoomList.vue'), meta: { requiresAuth: true } },
    { path: '/my/bookings', component: () => import('../views/MyBookings.vue'), meta: { requiresAuth: true } },
    { path: '/admin/bookings', component: () => import('../views/BookingAdmin.vue'), meta: { requiresAuth: true, requiresAdmin: true } },
    { path: '/:pathMatch(.*)*', redirect: '/rooms' },
  ],
})

router.beforeEach(to => {
  const { user, token } = useUserStore()
  if (!user || !token) return to.meta.requiresAuth ? '/login' : true
  if (!to.meta.requiresAuth || (to.meta.requiresAdmin && user.role !== 'admin')) return '/rooms'
})

export default router
