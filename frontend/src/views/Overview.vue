<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import request from '../api'
import { getSchedule } from '../schedule'
import { useUserStore } from '../store/user'

type Rooms = Awaited<ReturnType<typeof getSchedule>>
type Slot = Rooms[number]['slots'][number]
interface Booking extends Slot {
  title: string
  room?: { name: string }
  updated_at: string
}

const labels: Record<string, string> = {
  pending: '待审批', approved: '已通过', checked_in: '已签到', completed: '已完成',
  rejected: '已拒绝', cancelled: '已撤销', expired: '已过期',
}
const store = useUserStore()
const admin = computed(() => store.user?.role === 'admin')
const rooms = shallowRef<Rooms>()
const mine = shallowRef<Booking[]>()
const history = shallowRef<Booking[]>()
const loading = ref(true)
const now = ref(Date.now())
const hour = 3600000

function midnight(time: number, offset = 0) {
  const d = new Date(time)
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + offset).getTime()
}
const today = computed(() => midnight(now.value))
const tomorrow = computed(() => midnight(today.value, 1))
const shortDate = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric' })
const clock = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
function stamp(time: number) {
  return (midnight(time) === today.value ? '今天' : shortDate.format(time)) + ' ' + clock.format(time)
}
function percent(n: number, total: number) {
  return total ? Number((100 * n / total).toFixed(1)) + '%' : '—'
}

let version = 0
let timer: number
async function refresh() {
  const current = ++version
  now.value = Date.now()
  loading.value = true
  const [schedule, personal, all] = await Promise.allSettled([
    getSchedule(new Date(today.value), new Date(tomorrow.value)),
    request.get<Booking[]>('/bookings/my'),
    admin.value ? request.get<Booking[]>('/bookings') : undefined,
  ])
  if (current !== version) return
  rooms.value = schedule.status === 'fulfilled' ? schedule.value ?? [] : undefined
  mine.value = personal.status === 'fulfilled' ? personal.value.data ?? [] : undefined
  history.value = admin.value && all.status === 'fulfilled' ? all.value?.data ?? [] : undefined
  loading.value = false
}
watch(() => [store.user?.id, store.user?.role], () => {
  ++version
  mine.value = history.value = rooms.value = undefined
  if (store.user) void refresh()
})
onMounted(() => {
  void refresh()
  window.addEventListener('meetingnow:refresh', refresh)
  timer = window.setInterval(() => {
    const time = Date.now()
    if (midnight(time) !== today.value) {
      rooms.value = undefined
      void refresh()
    } else if (!loading.value && Math.floor(time / 60000) !== Math.floor(now.value / 60000)) {
      void refresh()
    } else now.value = time
  }, 10000)
})
onUnmounted(() => {
  ++version
  window.clearInterval(timer)
  window.removeEventListener('meetingnow:refresh', refresh)
})

function interval(slot: Slot) {
  return { start: Date.parse(slot.start_time), end: Date.parse(slot.end_time) }
}
const summary = computed(() => {
  const open = (rooms.value ?? []).filter(r => r.status === 'available')
  let free = 0, count = 0, pending = 0, occupied = 0
  for (const room of open) {
    const slots = (room.slots ?? []).map(s => ({ ...interval(s), status: s.status }))
      .filter(s => s.start < s.end && s.start < tomorrow.value && s.end > today.value)
      .sort((a, b) => a.start - b.start)
    if (!slots.some(s => s.start <= now.value && now.value < s.end)) free++
    count += slots.length
    // Clip to the local day and count overlapping minutes only once per room.
    let cursor = today.value
    for (const s of slots) {
      if (s.status === 'pending') pending++
      const end = Math.min(tomorrow.value, s.end)
      occupied += Math.max(0, end - Math.max(cursor, s.start))
      cursor = Math.max(cursor, end)
    }
  }
  return [
    { label: '当前空闲', value: free, hint: '共 ' + open.length + ' 间开放会议室' },
    { label: '今日场次', value: count, hint: '含跨日会议' },
    { label: '今日待审批', value: pending, hint: '已计入占用' },
    { label: '当日占用率', value: percent(occupied, open.length * (tomorrow.value - today.value)), hint: '日程占用时长 / 全天开放房时' },
  ]
})

const next = computed(() => (mine.value ?? [])
  .map(b => ({ ...b, ...interval(b) }))
  .filter(b => ['approved', 'checked_in', 'pending'].includes(b.status)
    && b.start < b.end && b.end > now.value)
  .sort((a, b) => a.start - b.start)[0])
const recent = computed(() => (mine.value ?? [])
  .map(b => ({ ...b, updated: Date.parse(b.updated_at) }))
  .filter(b => Number.isFinite(b.updated))
  .sort((a, b) => b.updated - a.updated || b.id - a.id).slice(0, 4))

const stats = computed(() => {
  const since = midnight(today.value, -6)
  const days = Array.from({ length: 7 }, (_, i) => {
    const start = midnight(since, i)
    return { start, end: Math.min(midnight(start, 1), now.value), hours: 0 }
  })
  const hours = Array.from({ length: 24 }, (_, h) => ({ h, count: 0 }))
  let expired = 0, attended = 0
  for (const b of history.value ?? []) {
    const { start, end } = interval(b)
    if (!(start < end && start <= now.value && end > since)) continue
    if (b.status === 'expired' && start >= since) expired++
    if (b.status !== 'completed' && b.status !== 'checked_in') continue
    if (start >= since) {
      attended++
      const bucket = hours[new Date(start).getHours()]
      if (bucket) bucket.count++
    }
    for (const d of days) {
      d.hours += Math.max(0, Math.min(end, d.end) - Math.max(start, d.start)) / hour
    }
  }
  const peaks = hours.filter(h => h.count).sort((a, b) => b.count - a.count).slice(0, 5)
  return {
    days, peaks, expired, attended, total: expired + attended,
    maxHours: Math.max(...days.map(d => d.hours)),
    maxCount: peaks[0]?.count ?? 0,
  }
})
</script>

<template>
  <section class="overview">
    <header>
      <div>
        <small>{{ shortDate.format(now) }} · {{ clock.format(now) }}</small>
        <h1>工作台</h1>
      </div>
      <el-button :loading="loading" @click="refresh">刷新</el-button>
    </header>
    <div class="links">
      <RouterLink to="/timeline">查看时间轴 ↗</RouterLink>
      <RouterLink to="/rooms">预约会议室</RouterLink>
      <RouterLink to="/my/bookings">我的预约</RouterLink>
      <RouterLink v-if="admin" to="/admin/bookings">预约审批</RouterLink>
    </div>

    <div v-if="rooms" class="metrics">
      <article v-for="item in summary" :key="item.label" class="glass">
        {{ item.label }}<strong>{{ item.value }}</strong><small>{{ item.hint }}</small>
      </article>
    </div>
    <p v-else role="status">{{ loading ? '正在读取今日日程…' : '日程加载失败，请刷新重试。' }}</p>

    <div v-if="mine" class="personal">
      <article class="glass">
        <header><h2>我的下场会议</h2><RouterLink to="/my/bookings">查看预约 →</RouterLink></header>
        <template v-if="next">
          <strong>{{ next.title || '未命名会议' }}</strong>
          <p>{{ stamp(next.start) }} – {{ midnight(next.end) === midnight(next.start) ? clock.format(next.end) : stamp(next.end) }}</p>
          <small>{{ next.room?.name || '会议室未知' }} · {{ labels[next.status] }}
            {{ next.start <= now && next.status !== 'pending' ? ' · 进行中' : '' }}</small>
        </template>
        <p v-else>暂无进行中或即将开始的会议</p>
      </article>
      <article class="glass">
        <h2>我的最近动态</h2>
        <div v-for="b in recent" :key="b.id" class="activity">
          <span>{{ b.title || '未命名会议' }}</span>
          <b>{{ labels[b.status] || '未知状态' }}</b>
          <small>{{ stamp(b.updated) }}</small>
        </div>
        <p v-if="!recent.length">暂无预约动态</p>
      </article>
    </div>
    <p v-else role="status">{{ loading ? '正在读取我的预约…' : '个人预约加载失败，请刷新重试。' }}</p>

    <template v-if="admin">
      <header class="section-title">
        <h2>数据驾驶舱</h2><small>近 7 天 · 含今日截至当前</small>
      </header>
      <div v-if="history" class="charts">
        <article class="glass">
          <h3>每日使用时长 · 小时</h3>
          <div v-if="stats.maxHours" class="columns">
            <div v-for="d in stats.days" :key="d.start">
              <small>{{ d.hours.toFixed(1) }}</small>
              <i :style="{ height: d.hours / stats.maxHours * 100 + 'px' }"></i>
              <small>{{ shortDate.format(d.start) }}</small>
            </div>
          </div>
          <p v-else>近 7 天暂无使用记录</p>
          <small>已签到和已完成会议按预约时段累计，仅计已过时长，跨日分摊。</small>
        </article>
        <article class="glass">
          <h3>热门开始时段 · 前五</h3>
          <div v-for="row in stats.peaks" :key="row.h" class="peak">
            <span>{{ String(row.h).padStart(2, '0') }}:00</span>
            <div><i :style="{ width: row.count / stats.maxCount * 100 + '%' }"></i></div>
            {{ row.count }} 场
          </div>
          <p v-if="!stats.peaks.length">暂无开场记录</p>
          <small>按已签到和已完成会议的预约开始小时统计，共 {{ stats.attended }} 场。</small>
        </article>
        <article class="glass">
          <h3>估算爽约率</h3>
          <template v-if="stats.total">
            <strong>{{ percent(stats.expired, stats.total) }}</strong>
            <div class="ratio"><i :style="{ width: percent(stats.expired, stats.total) }"></i></div>
            <p>过期 {{ stats.expired }} 场 · 已签到或完成 {{ stats.attended }} 场</p>
          </template>
          <p v-else>暂无可统计场次</p>
          <small>按预约开始时间统计，过期场次占过期、已签到及已完成场次的比例。过期含超时未审批，可能高估爽约。</small>
        </article>
      </div>
      <p v-else role="status">{{ loading ? '正在汇总预约…' : '统计加载失败，请刷新重试。' }}</p>
    </template>
  </section>
</template>

<style scoped>
.overview {
  --accent:var(--el-color-primary);
  display:grid;
  gap:18px;
  grid-template-columns:minmax(0,1fr);
  font-size:14px;
  font-variant-numeric:tabular-nums;
}
header,.links,.activity,.peak { display:flex; align-items:center; gap:10px; }
header { justify-content:space-between; flex-wrap:wrap; }
.links { flex-wrap:wrap; }
a,b,strong { color:var(--accent); }
a { text-decoration:none; }
a:hover { text-decoration:underline; }
.links a { padding:10px 16px; background:var(--surface); border-radius:12px; }
.links a:first-child { background:var(--accent); color:var(--on-primary); font-weight:650; }
h1,h2,h3,p { margin:0; }
h1 { font-size:28px; }
h2 { font-size:19px; }
h3 { font-size:16px; }
small,p { color:var(--el-text-color-secondary); line-height:1.65; }
small { font-size:13px; }
.metrics,.personal,.charts { display:grid; gap:16px; }
.metrics { grid-template-columns:repeat(4,minmax(0,1fr)); }
.personal { grid-template-columns:repeat(2,minmax(0,1fr)); }
.charts { grid-template-columns:1.3fr 1fr 1fr; }
article { padding:20px; min-width:0; overflow-wrap:anywhere; }
strong { display:block; margin:8px 0; font-size:32px; }
.personal strong { margin-top:20px; font-size:22px; color:inherit; }
.personal p { margin:14px 0 5px; }
.activity { margin-top:12px; }
.activity span { flex:1; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
.section-title { margin-top:10px; }
.charts article { display:flex; flex-direction:column; gap:12px; }
.charts article > small { margin-top:auto; }
.columns { display:grid; grid-template-columns:repeat(7,1fr); gap:3px; align-items:end; }
.columns div { display:grid; justify-items:center; gap:5px; }
.columns small { font-size:12px; }
i,.peak div,.ratio { display:block; border-radius:6px; }
i { background:var(--accent); height:100%; }
.columns i { width:60%; background:linear-gradient(var(--accent),#418fa9); }
.peak div,.ratio { height:9px; background:var(--line); }
.peak div { flex:1; }
.ratio { background:var(--accent); }
.ratio i { background:#ffb779; }
@media(max-width:960px) {
  .charts { grid-template-columns:1fr 1fr; }
  .charts article:first-child { grid-column:1/-1; }
}
@media(max-width:760px) {
  .overview { gap:14px; }
  .metrics,.links { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:10px; }
  .links a { text-align:center; padding:10px 4px; }
  .personal,.charts { grid-template-columns:minmax(0,1fr); }
  article { padding:14px; }
  strong { font-size:26px; }
  .activity { gap:6px; }
  small { font-size:12px; }
}
</style>
