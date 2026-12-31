<script setup lang="ts">
import { useRouter } from 'vue-router'
import { useUserStore } from './store/user'
import { SwitchButton } from '@element-plus/icons-vue'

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
      <RouterLink class="brand" to="/rooms"><img src="/favicon.svg" alt="">MeetingNow</RouterLink>
      <nav aria-label="主导航">
        <RouterLink to="/rooms">会议室</RouterLink>
        <RouterLink to="/my/bookings">我的预约</RouterLink>
        <RouterLink v-if="session.user.role === 'admin'" to="/admin/bookings">预约审批</RouterLink>
      </nav>
      <div class="profile">
        <span>{{ session.user.username }}</span>
        <el-button text circle :icon="SwitchButton" aria-label="退出登录" title="退出登录" @click="logout" />
      </div>
    </header>
    <main><RouterView /></main>
  </div>
  <RouterView v-else :key="$route.path" />
</template>
