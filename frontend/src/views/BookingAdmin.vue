<script setup lang="ts">
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useUserStore } from '../store/user'
import BookingList from '../components/BookingList.vue'

const userStore = useUserStore()
const router = useRouter()
if (userStore.user?.role !== 'admin') {
  ElMessage.error('仅管理员可访问预约审批')
  void router.replace('/rooms')
}
</script>

<template>
  <BookingList v-if="userStore.user?.role === 'admin'" admin />
</template>
