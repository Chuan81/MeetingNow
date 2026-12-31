<script setup lang="ts">
import ThemeToggle from '../components/ThemeToggle.vue'
import { ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import request from '../api'
import { useUserStore } from '../store/user'

const props = defineProps<{ register?: boolean }>()
const session = useUserStore()
const router = useRouter()
const route = useRoute()
const username = ref('')
const password = ref('')
const email = ref('')
const busy = ref(false)

async function submit() {
  if (busy.value) return
  if (!username.value.trim()) return ElMessage.warning('请填写用户名')
  busy.value = true
  try {
    const credentials = { username: username.value.trim(), password: password.value }
    if (props.register) {
      await request.post('/users/register', { ...credentials, email: email.value.trim() })
      ElMessage.success('注册成功，请登录')
      await router.replace({ path: '/login', query: route.query })
    } else {
      const { data } = await request.post('/users/login', credentials)
      session.setLogin(data.user, data.token)
      const next = route.query.next
      await router.replace(typeof next === 'string' && /^\/(scan\/\d+|door\/\d+|rooms|timeline|my\/bookings|admin\/(bookings|audit))$/.test(next) ? next : '/overview')
    }
  } catch {
    // The API interceptor displays request errors.
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="entry">
    <form class="glass auth" @submit.prevent="submit">
      <div class="brand"><img src="/favicon.svg" alt="">MeetingNow<ThemeToggle /></div>
      <h1>{{ register ? '创建账号' : '欢迎回来' }}</h1>
      <p>{{ register ? '注册后即可预约团队会议室' : '登录后预约会议室，管理你的日程' }}</p>
      <label>用户名<input v-model="username" required maxlength="50" autocomplete="username" placeholder="输入用户名"></label>
      <label v-if="register">邮箱<input v-model="email" type="email" required maxlength="100" autocomplete="email" placeholder="you@example.com"></label>
      <label>密码<input v-model="password" type="password" required :minlength="register ? 6 : 1"
        :autocomplete="register ? 'new-password' : 'current-password'" :placeholder="register ? '至少 6 个字符' : '输入密码'"></label>
      <el-button type="primary" native-type="submit" :loading="busy">{{ register ? '注册' : '登录' }}</el-button>
      <footer>{{ register ? '已有账号？' : '还没有账号？' }}
        <RouterLink :to="{ path: register ? '/login' : '/register', query: route.query }">{{ register ? '登录' : '立即注册' }}</RouterLink>
      </footer>
    </form>
  </main>
</template>

<style scoped>
.entry { min-height: 100dvh; display:grid; place-items:center; padding:24px 16px; }
.brand .theme-toggle { margin-left:auto; }
.auth { width:min(420px,100%); padding:clamp(25px,5vw,44px); border-radius:28px; }
h1 { margin:36px 0 6px; font-size:30px; }
p,footer { color:var(--el-text-color-secondary); font-size:14px; margin:0 0 28px; }
label { display:block; margin-top:18px; font-size:14px; }
input { display:block; width:100%; margin-top:8px; background:var(--field); border:1px solid var(--el-border-color); color: var(--ink); padding:14px; border-radius:12px; font:inherit; }
input::placeholder { color:var(--el-text-color-placeholder); }
input:focus { outline:2px solid var(--el-color-primary); }
.el-button { width:100%; margin:26px 0 20px; height:46px; font-size:16px; }
footer { margin:0; text-align:center; }
a { color:var(--el-color-primary); }
</style>
