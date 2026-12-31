<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useUserStore } from './store/user'
import { SwitchButton } from '@element-plus/icons-vue'

import { useRealtime } from './realtime'
import ThemeToggle from './components/ThemeToggle.vue'
import Notifications from './components/Notifications.vue'

useRealtime()
const session = useUserStore()
const router = useRouter()
function logout() {
  session.logout()
  router.replace('/login')
}
</script>

<template>
  <div v-if="$route.meta.requiresAuth && session.user" class="workspace">
    <header class="glass topbar">
      <RouterLink class="brand" to="/overview"><img src="/favicon.svg" alt="">MeetingNow</RouterLink>
      <nav aria-label="主导航">
        <RouterLink to="/overview">工作台</RouterLink>
        <RouterLink to="/timeline">日程</RouterLink>
        <RouterLink to="/rooms">会议室</RouterLink>
        <RouterLink to="/my/bookings">我的预约</RouterLink>
        <RouterLink v-if="session.user.role === 'admin'" to="/admin/bookings">预约审批</RouterLink>
        <RouterLink v-if="session.user.role === 'admin'" to="/admin/audit">审计</RouterLink>
      </nav>
      <div class="profile">
        <ThemeToggle />
        <Notifications />
        <span>{{ session.user.username }}</span>
        <el-button text circle :icon="SwitchButton" aria-label="退出登录" title="退出登录" @click="logout" />
      </div>
    </header>
    <main><RouterView :key="$route.path" /></main>
  </div>
  <RouterView v-else :key="$route.path" />
</template>
