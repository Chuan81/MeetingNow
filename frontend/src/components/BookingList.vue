<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import request from '../api'
import CalendarExport from './CalendarExport.vue'
import { useRefresh } from '../useRefresh'

const props = defineProps<{ admin?: boolean }>()
const statuses = {
  pending: '待审批', approved: '已通过', checked_in: '已签到',
  completed: '已完成', rejected: '已拒绝', cancelled: '已撤销', expired: '已过期',
}
interface Booking {
  id: number
  title: string
  room?: { name: string }
  user?: { username: string }
  start_time: string
  end_time: string
  status: keyof typeof statuses
}

const bookings = ref<Booking[]>([])
const filter = ref('')
const loading = ref(false)
const failed = ref(false)
const busy = ref<number>()
const locked = computed(() => loading.value || busy.value !== undefined)
const now = ref(Date.now())
const halfHour = 30 * 60 * 1000
const pending = computed(() => bookings.value.filter(b => b.status === 'pending').length)
const ready = computed(() => bookings.value.filter(canCheckIn).length)

function canCheckIn(b: Booking) {
  return b.status === 'approved' && now.value < Date.parse(b.end_time) && Math.abs(now.value - Date.parse(b.start_time)) <= halfHour
}

function priority(b: Booking) {
  if (props.admin ? b.status === 'pending' : canCheckIn(b)) return 0
  return ['pending', 'approved', 'checked_in'].includes(b.status) ? 1 : 2
}

const visible = computed(() => bookings.value
  .filter(b => !filter.value || filter.value === b.status)
  .sort((a, b) => priority(a) - priority(b) ||
    (Date.parse(a.start_time) - Date.parse(b.start_time)) * (priority(a) === 2 ? -1 : 1)))

const pad = (n: number) => String(n).padStart(2, '0')
const date = (d: Date) => `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())}`
const time = (d: Date) => `${pad(d.getHours())}:${pad(d.getMinutes())}`
function range(from: number, to: number) {
  const start = new Date(from)
  const end = new Date(to)
  if (!Number.isFinite(from) || !Number.isFinite(to)) return '时间未知'
  const endDate = date(start) === date(end) ? '' : date(end) + ' '
  return `${date(start)} ${time(start)} 至 ${endDate}${time(end)}`
}
function meetingTime(b: Booking) {
  return range(Date.parse(b.start_time), Date.parse(b.end_time))
}
function checkInHint(b: Booking) {
  const start = Date.parse(b.start_time)
  const cutoff = Math.min(start + halfHour, Date.parse(b.end_time))
  if (now.value >= Date.parse(b.end_time) || now.value > cutoff) return '签到已截止，请刷新状态'
  return '签到时段 ' + range(start - halfHour, cutoff)
}

async function refresh() {
  loading.value = true
  try {
    const res = await request.get<Booking[]>(props.admin ? '/bookings' : '/bookings/my')
    bookings.value = res.data ?? []
    failed.value = false
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

const actions = {
  approved: '通过', rejected: '拒绝', checkin: '签到', cancel: props.admin ? '强制撤销' : '撤销',
}
async function submit(b: Booking, action: keyof typeof actions) {
  if (locked.value) return
  const label = actions[action]
  const release = action === 'cancel' && b.status === 'approved' ? '撤销后将释放该时段。' : ''
  const confirmed = await ElMessageBox.confirm(
    `${b.room?.name || '未命名会议室'} · ${meetingTime(b)}。${release}`,
    `确认${label}「${b.title}」？`,
    {
      confirmButtonText: '确认' + label, cancelButtonText: '返回',
      confirmButtonClass: ['cancel', 'rejected'].includes(action) ? 'el-button--danger' : '',
    },
  ).then(() => true, () => false)
  if (!confirmed || locked.value) return

  busy.value = b.id
  const review = action === 'approved' || action === 'rejected'
  try {
    await request.put(`/bookings/${b.id}/${review ? 'approve' : action}`, review ? { status: action } : undefined)
    b.status = action === 'cancel' ? 'cancelled' : action === 'checkin' ? 'checked_in' : action
    ElMessage.success(label + '成功')
  } catch {
    // 响应拦截器已提示错误，重新查询以核对实际状态。
  } finally {
    await refresh()
    busy.value = undefined
  }
}

useRefresh(() => { if (!busy.value) void refresh() })
let timer: number
onMounted(() => {
  void refresh()
  timer = window.setInterval(() => { now.value = Date.now() }, 1000)
})
onUnmounted(() => window.clearInterval(timer))
</script>

<template>
  <section class="bookings">
    <header>
      <div>
        <h1>{{ admin ? '预约审批' : '我的预约' }}</h1>
        <p aria-live="polite">
          {{ loading ? '正在更新预约…' : failed ? '预约数据未更新' :
            admin ? `待审批 ${pending} 条` : `当前可签到 ${ready} 条` }}
        </p>
      </div>
      <div class="tools">
        <CalendarExport v-if="!admin" :bookings="bookings" />
        <select v-model="filter" aria-label="按预约状态筛选">
          <option value="">全部状态（{{ bookings.length }}）</option>
          <option v-for="(label, key) in statuses" :key="key" :value="key">{{ label }}</option>
        </select>
        <button :disabled="locked" @click="refresh">{{ failed ? '重试' : '刷新' }}</button>
      </div>
    </header>

    <p v-if="failed" class="error" role="alert">加载失败，请重试。已有记录可能不是最新状态。</p>
    <div class="card glass" :aria-busy="loading">
      <article v-for="b in visible" :key="b.id">
        <div class="subject">
          <h2>{{ b.title || '未命名会议' }}</h2>
          <p>{{ b.room?.name || '未命名会议室' }}<span v-if="admin"> · 申请人 {{ b.user?.username || '未知' }}</span></p>
        </div>
        <div class="schedule">
          {{ meetingTime(b) }}
          <p v-if="!admin && b.status === 'approved'">{{ checkInHint(b) }}</p>
        </div>
        <span class="badge" :class="b.status">{{ statuses[b.status] || '未知状态' }}</span>
        <div class="actions">
          <span v-if="busy === b.id" role="status">处理中…</span>
          <template v-else-if="admin && b.status === 'pending'">
            <button class="primary" :disabled="locked" @click="submit(b, 'approved')">通过</button>
            <button class="danger" :disabled="locked" @click="submit(b, 'rejected')">拒绝</button>
          </template>
          <template v-else-if="b.status === 'approved' || (!admin && b.status === 'pending')">
            <button v-if="!admin && b.status === 'approved'" class="primary"
              :disabled="locked || !canCheckIn(b)" @click="submit(b, 'checkin')">签到</button>
            <button class="danger" :disabled="locked" @click="submit(b, 'cancel')">{{ actions.cancel }}</button>
          </template>
        </div>
      </article>
      <div v-if="!visible.length && !failed" class="empty">
        {{ loading ? '正在加载预约…' : filter ? '暂无符合条件的预约' : '暂无预约记录' }}
        <button v-if="filter && !loading" @click="filter = ''">查看全部</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.bookings {
  color: var(--ink);
  font-size: 14px;
  line-height: 1.6;
  container-type: inline-size;
}
header, .tools, .actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
header { justify-content: space-between; margin-bottom: 18px; }
h1, h2, p { margin: 0; color: inherit; }
h1 { font-size: 24px; }
h2 { font-size: 16px; }
p { margin-top: 4px; color: var(--el-text-color-secondary); font-size: 13px; }
header p { color: var(--el-color-primary); }
button, select {
  font: inherit;
  color: var(--ink);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 10px;
  min-height: 38px;
  padding: 6px 14px;
  cursor: pointer;
}
option { background:var(--el-bg-color-overlay); }
button:enabled:hover, select:hover { border-color: var(--el-color-primary); }
button:focus-visible, select:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
button:disabled { opacity: .5; cursor: not-allowed; }
.primary {
  background: var(--el-color-primary);
  border-color: transparent;
  color: var(--on-primary);
  font-weight: 600;
}
.primary:enabled:hover { filter: brightness(1.1); }
.danger, .error { color: var(--danger); }
.danger:enabled:hover { border-color: currentColor; }
.error { margin-bottom: 12px; }
.card { border-radius: 14px; overflow: hidden; }
article {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(250px, 1.2fr) auto 144px;
  gap: 20px;
  align-items: center;
  padding: 20px 22px;
  overflow-wrap: anywhere;
}
article + article { border-top: 1px solid var(--line); }
article:hover { background: var(--surface); }
.schedule { font-variant-numeric: tabular-nums; }
.badge {
  justify-self: end;
  color: var(--el-text-color-secondary);
  background: var(--surface);
  border-radius: 14px;
  padding: 3px 12px;
  font-size: 13px;
  white-space: nowrap;
}
.pending { color: var(--warning); background: rgba(255, 191, 75, .12); }
.approved { color: var(--el-color-primary); background: rgba(45, 225, 224, .1); }
.checked_in { color: var(--success); background: rgba(65, 224, 155, .12); }
.rejected, .expired { color: var(--danger); background: rgba(255, 111, 135, .12); }
.actions { justify-content: flex-end; color: var(--el-text-color-secondary); }
.empty { text-align: center; padding: 48px 12px; color: var(--el-text-color-secondary); }
.empty button { display: block; margin: 12px auto 0; }
@container (max-width: 760px) {
  article { grid-template-columns: minmax(0, 1fr) auto; gap: 12px; padding: 16px; }
  .badge { grid-area: 1 / 2; align-self: start; }
  .schedule, .actions { grid-column: 1 / -1; }
  .actions:empty { display: none; }
  .actions button, select { flex: 1; min-width: 0; }
  button, select { min-height: 44px; }
}
@container (max-width: 480px) {
  .tools { width: 100%; }
  h1 { font-size: 21px; }
}
</style>
