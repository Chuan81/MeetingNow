import { createRouter, createWebHistory } from 'vue-router'
import { useUserStore } from '../store/user'
import Auth from '../views/Auth.vue'

const member = { requiresAuth: true }
const admin = { ...member, requiresAdmin: true }
const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: Auth },
    { path: '/register', component: Auth, props: { register: true } },
    { path: '/overview', component: () => import('../views/Overview.vue'), meta: member },
    { path: '/timeline', component: () => import('../views/Timeline.vue'), meta: member },
    { path: '/rooms', component: () => import('../views/RoomList.vue'), meta: member },
    { path: '/door/:id(\\d+)', component: () => import('../views/Door.vue'), meta: member },
    { path: '/scan/:id(\\d+)', component: () => import('../views/Scan.vue'), meta: member },
    { path: '/my/bookings', component: () => import('../views/MyBookings.vue'), meta: member },
    { path: '/admin/bookings', component: () => import('../views/BookingAdmin.vue'), meta: admin },
    { path: '/admin/audit', component: () => import('../views/Audit.vue'), meta: admin },
    { path: '/:pathMatch(.*)*', redirect: '/overview' },
  ],
})

router.beforeEach(to => {
  const { user, token } = useUserStore()
  if (!user || !token) {
    if (!to.meta.requiresAuth) return true
    return { path: '/login', query: { next: to.path } }
  }
  if (!to.meta.requiresAuth || (to.meta.requiresAdmin && user.role !== 'admin')) return '/overview'
})

export default router
