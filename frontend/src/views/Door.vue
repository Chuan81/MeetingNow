<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import QRCode from 'qrcode'
import { getSchedule, type ScheduleRoom } from '../schedule'

const route = useRoute()
const id = computed(() => Number(route.params.id))
const panel = ref<HTMLElement>()
const full = ref(false)
const room = ref<ScheduleRoom>()
const error = ref('')
const qr = ref('')
const qrFailed = ref(false)
const now = ref(Date.now())
const day = 86400000
const labels: Record<string, string> = { pending: '待审批', approved: '已预约', checked_in: '已签到' }
const slots = computed(() => (room.value?.slots ?? [])
  .filter(s => labels[s.status] && Date.parse(s.end_time) > now.value)
  .sort((a, b) => Date.parse(a.start_time) - Date.parse(b.start_time)))
const current = computed(() => slots.value.find(s => Date.parse(s.start_time) <= now.value))
const upcoming = computed(() => slots.value.filter(s => Date.parse(s.start_time) > now.value))
const status = computed(() => {
  if (room.value?.status === 'maintenance') return '维护中'
  if (!current.value) return '空闲中'
  return current.value.status === 'checked_in' ? '使用中' : labels[current.value.status]
})
const clock = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false })
function time(value: string) {
  const date = new Date(value)
  const today = date.toDateString() === new Date(now.value).toDateString()
  return (today ? '' : '明天 ') + clock.format(date)
}

let version = 0
async function refresh() {
  const ticket = ++version
  const start = new Date()
  try {
    const rooms = await getSchedule(start, new Date(start.getTime() + day))
    if (ticket !== version) return
    room.value = rooms.find(r => r.id === id.value)
    error.value = room.value ? '' : '未找到该会议室'
  } catch {
    if (ticket !== version) return
    room.value = undefined
    error.value = '无法获取会议室日程'
  }
}

async function makeQr() {
  const target = id.value
  qr.value = ''
  qrFailed.value = false
  try {
    const data = await QRCode.toDataURL(`${window.location.origin}/scan/${target}`, { width: 512 })
    if (target === id.value) qr.value = data
  } catch {
    if (target === id.value) qrFailed.value = true
  }
}

watch(id, () => {
  room.value = undefined
  error.value = ''
  void refresh()
  void makeQr()
}, { immediate: true })

function syncFull() {
  full.value = document.fullscreenElement === panel.value
}
async function toggleFull() {
  if (document.fullscreenElement) await document.exitFullscreen()
  else if (full.value) full.value = false
  else {
    try {
      await panel.value!.requestFullscreen()
    } catch {
      full.value = true // 部分移动浏览器仅支持铺满视口
    }
  }
}

const tick = window.setInterval(() => { now.value = Date.now() }, 1000)
const poll = window.setInterval(refresh, 60000)
document.addEventListener('fullscreenchange', syncFull)
window.addEventListener('meetingnow:refresh', refresh)
onUnmounted(() => {
  window.clearInterval(tick)
  window.clearInterval(poll)
  document.removeEventListener('fullscreenchange', syncFull)
  window.removeEventListener('meetingnow:refresh', refresh)
})
</script>

<template>
  <section ref="panel" class="door" :class="{ full }">
    <header>
      <time>{{ new Date(now).toLocaleDateString('zh-CN', { month: 'long', day: 'numeric', weekday: 'short' }) }} · {{ clock.format(now) }}</time>
      <el-button @click="toggleFull">{{ full ? '退出全屏' : '全屏显示' }}</el-button>
    </header>
    <div v-if="room" class="layout">
      <article class="glass">
        <span>{{ room.location }} · 可容纳 {{ room.capacity }} 人</span>
        <h1>{{ room.name }}</h1>
        <strong :class="{ occupied: status !== '空闲中' }">{{ status }}</strong>
        <span v-if="current && room.status !== 'maintenance'">
          {{ time(current.start_time) }} – {{ time(current.end_time) }}
        </span>
        <h2>未来 24 小时</h2>
        <div v-for="slot in upcoming" :key="slot.id" class="slot">
          <span>{{ time(slot.start_time) }} – {{ time(slot.end_time) }}</span>
          <span>{{ labels[slot.status] }}</span>
        </div>
        <span v-if="!upcoming.length">暂无后续预约</span>
      </article>
      <aside class="glass">
        <img v-if="qr" :src="qr" :alt="room.name + '签到二维码'">
        <el-button v-else-if="qrFailed" @click="makeQr">重新生成二维码</el-button>
        <h2>扫码签到</h2>
        <span>会议开始前 30 分钟开放</span>
      </aside>
    </div>
    <p v-else role="status">
      {{ error || '正在获取日程…' }}
      <el-button v-if="error" @click="refresh">重试</el-button>
    </p>
  </section>
</template>

<style scoped>
.door { font-variant-numeric: tabular-nums; color: var(--el-text-color-secondary); }
.full, .door:fullscreen {
  position: fixed; inset: 0; z-index: 2000; overflow: auto; padding: 4vw;
  background: radial-gradient(ellipse at top left, var(--door-glow), var(--canvas) 70%);
}
header, .slot { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
header { margin-bottom: 20px; font-size: clamp(16px, 2vw, 28px); }
.layout { display: grid; grid-template-columns: 1.6fr 1fr; gap: 20px; align-items: start; }
article, aside { min-width: 0; padding: clamp(20px, 3vw, 54px); font-size: clamp(16px, 1.5vw, 24px); }
h1, h2 { color: var(--ink); overflow-wrap: anywhere; }
h1 { font-size: clamp(32px, 5vw, 96px); margin: 12px 0; }
strong { display: inline-block; color: var(--el-color-primary); font-size: 1.65em; margin-right: 16px; }
.occupied { color: var(--warning); }
h2 { font-size: 1.15em; margin: 1.6em 0 .6em; }
.slot { border-top: 1px solid var(--line); padding: 14px 0; }
aside { text-align: center; position: sticky; top: 20px; }
img { width: min(100%, 42vh); border-radius: 12px; display: block; margin: auto; }
@media (max-width: 700px) {
  .layout { grid-template-columns: 1fr; }
  aside { position: static; }
  img { max-width: 220px; }
}
</style>
