<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import request from '../api'

interface Booking {
  id: number
  room_id: number
  room?: { name: string }
  title: string
  status: string
  start_time: string
  end_time: string
}

const route = useRoute()
const roomId = computed(() => Number(route.params.id))
const bookings = ref<Booking[]>([])
const now = ref(Date.now())
const loading = ref(false)
const failed = ref(false)
const busy = ref<number>()
const success = ref('')
const failure = ref('')
const halfHour = 30 * 60 * 1000

function eligible(b: Booking, at: number) {
  return b.room_id === roomId.value && b.status === 'approved' &&
    Math.abs(at - Date.parse(b.start_time)) <= halfHour && at < Date.parse(b.end_time)
}
const ready = computed(() => bookings.value.filter(b => eligible(b, now.value))
  .sort((a, b) => Date.parse(a.start_time) - Date.parse(b.start_time)))
const format = new Intl.DateTimeFormat('zh-CN', {
  month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
})
function range(b: Booking) {
  return format.format(Date.parse(b.start_time)) + ' 至 ' + format.format(Date.parse(b.end_time))
}

let version = 0
async function refresh() {
  const ticket = ++version
  loading.value = true
  try {
    const res = await request.get<Booking[]>('/bookings/my')
    if (ticket !== version) return
    bookings.value = (res.data ?? []).filter(b => b.room_id === roomId.value && b.status === 'approved')
    failed.value = false
    now.value = Date.now()
  } catch {
    if (ticket !== version) return
    bookings.value = []
    failed.value = true
  } finally {
    if (ticket === version) loading.value = false
  }
}

let page = 0
async function checkIn(b: Booking) {
  if (busy.value !== undefined || loading.value) return
  const origin = page
  busy.value = b.id
  try {
    const confirmed = await ElMessageBox.confirm(
      `${b.room?.name || '会议室 #' + b.room_id} · ${range(b)}`,
      `确认签到「${b.title}」？`,
      { confirmButtonText: '确认签到', cancelButtonText: '取消' },
    ).then(() => true, () => false)
    if (!confirmed || origin !== page) return
    success.value = failure.value = ''
    const latest = bookings.value.find(item => item.id === b.id)
    if (!latest || !eligible(latest, Date.now()) || latest.start_time !== b.start_time ||
      latest.end_time !== b.end_time || latest.title !== b.title) {
      failure.value = '预约或签到时段已变化，请重新核对。'
    } else {
      try {
        await request.put(`/bookings/${b.id}/checkin`)
        if (origin === page) {
          bookings.value = bookings.value.filter(item => item.id !== b.id)
          success.value = `「${b.title}」签到成功`
        }
      } catch {
        if (origin === page) failure.value = '未能确认签到结果，请核对预约状态后重试。'
      }
    }
    if (origin === page) await refresh()
  } finally {
    if (origin === page) busy.value = undefined
  }
}

watch(roomId, () => {
  page++
  busy.value = undefined
  success.value = failure.value = ''
  bookings.value = []
  void refresh()
}, { immediate: true })
const tick = window.setInterval(() => { now.value = Date.now() }, 1000)
window.addEventListener('meetingnow:refresh', refresh)
onUnmounted(() => {
  page++
  window.clearInterval(tick)
  window.removeEventListener('meetingnow:refresh', refresh)
})
</script>

<template>
  <section class="scan">
    <header>
      <h1>会议签到</h1>
      <el-button :loading="loading" :disabled="busy !== undefined" @click="refresh">刷新</el-button>
    </header>
    <p>仅显示本会议室中你已获批准的预约。请在开始前后 30 分钟内、会议结束前签到。</p>
    <h2 v-if="success" role="status">{{ success }}</h2>
    <p v-if="failure" role="alert">{{ failure }}</p>
    <p v-if="loading && !ready.length" role="status">正在查询我的预约…</p>
    <div v-else-if="failed" class="glass">
      <p>无法加载预约，请检查网络后重试。</p>
      <el-button @click="refresh">重新查询</el-button>
    </div>
    <div v-else-if="!ready.length" class="glass">
      {{ success ? '暂无其他可签到的预约' : '该会议室暂无可签到的预约' }}
    </div>
    <article v-for="b in ready" :key="b.id" class="glass">
      <span>{{ b.room?.name || '会议室 #' + b.room_id }}</span>
      <h2>{{ b.title }}</h2>
      <p>{{ range(b) }}</p>
      <el-button type="primary" size="large" :loading="busy === b.id"
        :disabled="loading || busy !== undefined" @click="checkIn(b)">签到</el-button>
    </article>
    <RouterLink to="/my/bookings">查看我的预约</RouterLink>
  </section>
</template>

<style scoped>
.scan { width: min(100%, 560px); margin: auto; overflow-wrap: anywhere; }
header { display: flex; align-items: center; justify-content: space-between; }
h1 { margin: 0; font-size: 28px; }
h2 { font-size: 21px; margin: 10px 0; }
p { line-height: 1.7; color: var(--el-text-color-secondary); }
.glass { padding: 22px; margin: 18px 0; }
article .el-button { width: 100%; }
span, a, [role="status"] { color: var(--el-color-primary); }
[role="alert"] { color: var(--danger); }
a { display: inline-block; padding: 10px 0; }
</style>
