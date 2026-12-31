<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElBadge, ElPopover } from 'element-plus'
import { Bell } from '@element-plus/icons-vue'
import { useUserStore } from '../store/user'
import request from '../api'

interface Booking {
  id: number
  title: string
  start_time: string
  end_time: string
  status: string
  room?: { name: string }
}
interface Snapshot {
  title: string
  room: string
  start: number
  end: number
  status: string
  reminded: boolean
}
interface Notice {
  label: string
  detail: string
  created: number
  read: boolean
}
interface Inbox {
  previous?: Record<string, Snapshot>
  messages: Notice[]
}

const labels: Record<string, string> = {
  pending: '待审批', approved: '已通过', rejected: '已拒绝', checked_in: '已签到',
  cancelled: '已撤销', expired: '已过期', completed: '已完成',
}
const store = useUserStore()
const inbox = ref<Inbox>({ messages: [] })
const unread = computed(() => inbox.value.messages.filter(m => !m.read).length)
const open = ref(false)
const failed = ref(false)
const loading = ref(false)
const formatter = new Intl.DateTimeFormat('zh-CN', {
  month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false,
})
const format = (time: number) => Number.isFinite(time) ? formatter.format(time) : '时间未知'
let storageKey = ''

function restore() {
  try {
    const saved = JSON.parse(localStorage.getItem(storageKey) || 'null')
    if (Array.isArray(saved?.messages)) inbox.value = saved
  } catch {
    // 浏览器限制本地存储时仍可使用当前会话的消息。
  }
}
function save() {
  if (!storageKey) return
  try {
    localStorage.setItem(storageKey, JSON.stringify(inbox.value))
  } catch {
    // 保留内存中的已读状态。
  }
}

function markRead(message?: Notice) {
  if (message) message.read = true
  else inbox.value.messages.forEach(m => { m.read = true })
  save()
}

function notify(label: string, booking: Snapshot) {
  const detail = [booking.title, booking.room, format(booking.start) + ' 至 ' + format(booking.end)]
    .filter(Boolean).join(' · ')
  inbox.value.messages.unshift({ label, detail, created: Date.now(), read: false })
  inbox.value.messages.splice(50)
}

function checkReminders() {
  const now = Date.now()
  let changed = false
  for (const b of Object.values<Snapshot>(inbox.value.previous ?? {})) {
    const remaining = b.start - now
    if (b.status === 'approved' && !b.reminded && remaining > 0 && remaining <= 15 * 60000) {
      notify('会议即将开始', b)
      b.reminded = true
      changed = true
    }
  }
  if (changed) save()
}

function compare(bookings: Booking[]) {
  const previous = inbox.value.previous
  const next: Record<string, Snapshot> = {}
  for (const b of bookings) {
    const old = previous?.[b.id]
    const start = Date.parse(b.start_time)
    const current: Snapshot = {
      title: b.title, room: b.room?.name || '', status: b.status,
      start, end: Date.parse(b.end_time), reminded: old?.start === start && old.reminded,
    }
    next[b.id] = current
    const status = labels[b.status] || b.status
    if (!old) {
      if (previous) notify('新增预约 · ' + status, current)
      continue
    }
    const changes: string[] = []
    if (old.status !== b.status) {
      changes.push(old.status === 'pending' && b.status === 'approved' ? '审批通过' : '预约' + status)
    }
    if (old.start !== start || old.end !== current.end) changes.push('时间变更')
    if (old.room !== current.room) changes.push('会议室变更')
    if (old.title !== current.title) changes.push('标题变更')
    if (changes.length) notify(changes.join(' · '), current)
  }
  for (const [id, old] of Object.entries<Snapshot>(previous ?? {})) {
    if (!next[id]) notify('预约已移除', old)
  }
  inbox.value.previous = next
  checkReminders()
  save()
}

watch(() => store.user?.role && store.user.id, (id, _, onCleanup) => {
  open.value = failed.value = loading.value = false
  inbox.value = { messages: [] }
  storageKey = id ? 'meetingnow:notifications:v1:' + id : ''
  if (!id) return
  restore()

  let active = true
  let queued = false
  let ready = false
  async function refresh() {
    if (loading.value) {
      queued = true
      return
    }
    loading.value = true
    try {
      const res = await request.get<Booking[]>('/bookings/my')
      if (!active) return
      compare(res.data ?? [])
      ready = true
      failed.value = false
    } catch {
      if (active) failed.value = true
    } finally {
      if (active) {
        loading.value = false
        if (queued) {
          queued = false
          void refresh()
        }
      }
    }
  }
  function sync(event: StorageEvent) {
    if (event.key === storageKey) restore()
  }
  const timer = window.setInterval(() => {
    if (ready && !loading.value) checkReminders()
  }, 30000)
  window.addEventListener('storage', sync)
  window.addEventListener('meetingnow:refresh', refresh)
  window.addEventListener('focus', refresh)
  void refresh()
  onCleanup(() => {
    active = false
    window.clearInterval(timer)
    window.removeEventListener('storage', sync)
    window.removeEventListener('meetingnow:refresh', refresh)
    window.removeEventListener('focus', refresh)
  })
}, { immediate: true })
</script>

<template>
  <el-popover v-if="store.user?.role" v-model:visible="open" trigger="click" placement="bottom-end"
    width="min(360px, 92vw)" popper-class="glass meeting-inbox" :show-arrow="false">
    <template #reference>
      <el-button class="bell" text circle :aria-label="'站内消息，' + unread + ' 条未读'" title="站内消息">
        <el-badge :value="unread" :hidden="!unread" :max="99">
          <el-icon :size="18"><Bell /></el-icon>
        </el-badge>
      </el-button>
    </template>
    <div class="heading">
      <strong>站内消息 · {{ unread }} 条未读</strong>
      <el-button link type="primary" :disabled="!unread" @click="markRead()">全部已读</el-button>
    </div>
    <p v-if="failed" role="status">消息更新失败，请稍后刷新</p>
    <div v-if="inbox.messages.length" class="messages">
      <button v-for="(m, index) in inbox.messages" :key="index" type="button"
        :class="{ unread: !m.read }" :aria-label="(m.read ? '已读' : '点击标为已读') + m.label + m.detail"
        @click="markRead(m)">
        <div class="heading"><strong>{{ m.label }}</strong><time>{{ format(m.created) }}</time></div>
        {{ m.detail }}
      </button>
    </div>
    <p v-else-if="!failed">{{ loading ? '正在加载…' : '暂无消息' }}</p>
    <RouterLink to="/my/bookings" @click="open = false">查看我的预约 →</RouterLink>
  </el-popover>
</template>

<style scoped>
:global(.el-popover.meeting-inbox.glass) { background:var(--overlay); border-radius:16px; }
.bell :deep(span) { overflow:visible; }
.heading { display:flex; align-items:center; justify-content:space-between; gap:8px; }
.messages { max-height:min(54dvh,420px); overflow:auto; margin-top:10px; }
button { display:block; width:100%; text-align:left; padding:12px 6px; border:0; border-top:1px solid var(--line);
  color:var(--el-text-color-secondary); background:transparent; cursor:pointer; line-height:1.65; overflow-wrap:anywhere; }
button:hover { background:var(--surface); }
time { flex-shrink:0; font-size:12px; }
.unread strong, a { color:var(--el-color-primary); }
.unread strong::before { content:'● '; font-size:10px; }
p, a { display:block; text-align:center; padding:12px 0 4px; text-decoration:none; }
</style>
