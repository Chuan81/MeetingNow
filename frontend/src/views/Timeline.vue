<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import RoomBooking from '../components/RoomBooking.vue'
import { getSchedule, type ScheduleRoom } from '../schedule'

type Range = { start: number; end: number }
type Pick = Range & { room: ScheduleRoom }
const states: Record<string, string> = {
  pending: '待审批', approved: '已通过', checked_in: '已签到', completed: '已完成',
}
const minute = 60000
const step = 15 * minute
const pad = (n: number) => String(n).padStart(2, '0')
function localDate(d: Date) {
  return [d.getFullYear(), pad(d.getMonth() + 1), pad(d.getDate())].join('-')
}
const now = ref(Date.now())
const date = ref(localDate(new Date()))
const midnight = computed(() => new Date(date.value + 'T00:00').getTime())
function shifted(days: number) {
  const d = new Date(midnight.value)
  d.setDate(d.getDate() + days)
  return d
}
const tomorrow = computed(() => shifted(1).getTime())
const duration = computed(() => tomorrow.value - midnight.value)
const today = computed(() => now.value >= midnight.value && now.value < tomorrow.value)
const ticks = computed(() => Array.from({ length: duration.value / step + 1 }, (_, i) => midnight.value + i * step))
const hours = computed(() => ticks.value.slice(0, -1).filter(t => new Date(t).getMinutes() === 0))
function clock(t: number) {
  const d = new Date(t)
  return t === tomorrow.value ? '24:00' : pad(d.getHours()) + ':' + pad(d.getMinutes())
}
function label(r: Range) {
  return clock(r.start) + '–' + clock(r.end)
}
function position(t: number) {
  return Math.max(0, Math.min(100, (t - midnight.value) / duration.value * 100))
}
function span(r: Range) {
  return { left: position(r.start) + '%', width: (position(r.end) - position(r.start)) + '%' }
}

const rooms = ref<ScheduleRoom[]>([])
const loading = ref(false)
const failed = ref(false)
const board = ref<HTMLDivElement>()
const axis = ref<HTMLDivElement>()
const people = ref<number>()
const equipment = ref('')
const from = ref<number>()
const to = ref<number>()
const touchDrag = ref(false)
const booking = ref<Pick>()
const preview = ref<Pick>()
const anchor = ref<{ id: number; time: number; x: number }>()
const period = computed(() => from.value != null && to.value != null && from.value < to.value
  ? { start: from.value, end: to.value } : undefined)

function reset() {
  people.value = from.value = to.value = undefined
  equipment.value = ''
}

function earliest(room: ScheduleRoom, time: number) {
  return time + room.min_advance_time * minute
}
function blocks(room: ScheduleRoom) {
  return (room.slots ?? []).map(s => ({
    id: s.id, status: s.status,
    start: Math.max(midnight.value, Date.parse(s.start_time)),
    end: Math.min(tomorrow.value, Date.parse(s.end_time)),
  })).filter(s => s.start < s.end).sort((a, b) => a.start - b.start)
}
function reason(room: ScheduleRoom, range: Range, time: number) {
  if (room.status === 'maintenance') return '维护中'
  if (range.start < time) return '时段已过'
  if (range.start < earliest(room, time)) return '须提前 ' + room.min_advance_time + ' 分钟'
  const conflict = blocks(room).find(s => s.start < range.end && range.start < s.end)
  return conflict ? label(conflict) + ' ' + (states[conflict.status] || '已占用') : ''
}
function firstFree(room: ScheduleRoom): Range | undefined {
  if (room.status === 'maintenance') return
  const round = (t: number) => Math.ceil(t / step) * step
  let start = Math.max(midnight.value, round(earliest(room, now.value)))
  for (const slot of blocks(room)) {
    if (slot.start >= start + 2 * step) break
    start = Math.max(start, round(slot.end))
  }
  if (start + 2 * step <= tomorrow.value) return { start, end: start + 2 * step }
}
const rows = computed(() => {
  const terms = equipment.value.trim().toLowerCase().split(/[\s,，、]+/)
  const matches = rooms.value.filter(room => room.capacity >= (people.value || 0)
    && terms.every(t => room.equipment.toLowerCase().includes(t))
    && (!period.value || !reason(room, period.value, now.value)))
  if (people.value) matches.sort((a, b) => a.capacity - b.capacity)
  return matches.map(room => ({ room, slots: blocks(room), free: period.value || firstFree(room) }))
})
const best = computed(() => people.value ? rows.value.find(row => row.free) : undefined)
const hint = computed(() => {
  const p = preview.value
  if (!p) return ''
  if (!anchor.value) {
    const occupied = blocks(p.room).find(s => s.start <= p.start && p.start < s.end)
    if (occupied) return p.room.name + ' · ' + label(occupied) + ' · ' + (states[occupied.status] || '已占用')
  }
  return p.room.name + ' · ' + label(p) + ' · ' + (reason(p.room, p, now.value) || '可预约')
})

function focusTime() {
  if (!board.value || !axis.value) return
  const target = from.value ?? (today.value ? now.value : midnight.value + 8 * 60 * minute)
  board.value.scrollLeft = axis.value.clientWidth * position(target) / 100 - 40
}
function go(day: Date) {
  date.value = localDate(day)
  focusTime()
}
function changeDate(event: Event) {
  const field = event.target as HTMLInputElement
  if (field.value && field.validity.valid) date.value = field.value
  else field.value = date.value
}
watch(from, start => {
  if (start == null) to.value = undefined
  else if (!to.value || to.value <= start) to.value = Math.min(start + 4 * step, tomorrow.value)
  nextTick(focusTime)
})
watch(board, () => nextTick(focusTime))
let requestId = 0
async function load() {
  const id = ++requestId
  loading.value = true
  failed.value = false
  now.value = Date.now()
  try {
    const result = await getSchedule(new Date(midnight.value), new Date(tomorrow.value))
    if (id !== requestId) return
    rooms.value = result
    cancel()
  } catch {
    if (id === requestId) failed.value = true
  } finally {
    if (id === requestId) loading.value = false
  }
}
watch(date, () => {
  const oldStart = from.value
  const oldEnd = to.value
  if (oldStart && oldEnd) {
    const d = new Date(oldStart)
    const start = new Date(midnight.value)
    start.setHours(d.getHours(), d.getMinutes())
    from.value = start.getTime()
    to.value = Math.min(from.value + oldEnd - oldStart, tomorrow.value)
  }
  rooms.value = []
  cancel()
  load()
})
let timer: number
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    const previous = now.value
    now.value = Date.now()
    // A no-show can release a room without any write from another client.
    if (today.value && !loading.value && !anchor.value && Math.floor(previous / minute) !== Math.floor(now.value / minute)) void load()
  }, 15000)
  window.addEventListener('meetingnow:refresh', load)
})
onUnmounted(() => {
  requestId++
  window.clearInterval(timer)
  window.removeEventListener('meetingnow:refresh', load)
})

function reserve(room: ScheduleRoom, range: Range) {
  const error = reason(room, range, Date.now())
  if (error) return ElMessage.warning(error)
  booking.value = { room, start: range.start, end: range.end }
}
function cancel() {
  anchor.value = undefined
  preview.value = undefined
}
function timeAt(e: PointerEvent) {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  const x = (e.clientX - rect.left) / rect.width * duration.value / step
  const index = anchor.value && e.clientX > anchor.value.x + 5 ? Math.ceil(x) - 1 : Math.floor(x)
  return Math.min(tomorrow.value - step, midnight.value + Math.max(0, index) * step)
}
function begin(e: PointerEvent, room: ScheduleRoom) {
  if (!e.isPrimary || e.button !== 0) return
  const track = e.currentTarget as HTMLElement
  track.setPointerCapture(e.pointerId)
  anchor.value = { id: e.pointerId, time: timeAt(e), x: e.clientX }
  move(e, room)
}
function move(e: PointerEvent, room: ScheduleRoom) {
  const a = anchor.value
  if (!e.isPrimary || (a && a.id !== e.pointerId)) return
  const time = timeAt(e)
  if (a && Math.abs(e.clientX - a.x) > 5 && (e.pointerType !== 'touch' || touchDrag.value)) {
    preview.value = { room, start: Math.min(a.time, time), end: Math.max(a.time, time) + step }
  } else {
    const start = a?.time ?? time
    const selected = period.value
    const range = selected && start >= selected.start && start < selected.end
      ? selected : { start, end: Math.min(start + 2 * step, tomorrow.value) }
    preview.value = { room, ...range }
  }
}
function finish(e: PointerEvent, room: ScheduleRoom) {
  const a = anchor.value
  if (!a || a.id !== e.pointerId) return
  move(e, room)
  const pick = preview.value
  cancel()
  if (e.pointerType === 'touch' && !touchDrag.value && Math.abs(e.clientX - a.x) > 8) return
  if (pick) reserve(room, pick)
}
</script>

<template>
  <section class="timeline">
    <header>
      <h1>会议室日程</h1>
      <div class="dates">
        <el-button @click="go(new Date())">今天</el-button>
        <button aria-label="前一天" @click="go(shifted(-1))">‹</button>
        <input type="date" :value="date" aria-label="日程日期" @change="changeDate">
        <button aria-label="后一天" @click="go(shifted(1))">›</button>
      </div>
    </header>
    <div class="glass filters">
      <el-input-number v-model="people" :min="1" :precision="0" controls-position="right"
        placeholder="参会人数" aria-label="参会人数" />
      <el-input v-model="equipment" clearable placeholder="设备，多个用空格分隔" aria-label="所需设备" />
      <div class="times">
        <select v-model="from" aria-label="空闲开始时间">
          <option :value="undefined">不限时段</option>
          <option v-for="t in ticks.slice(0, -1)" :key="t" :value="t">{{ clock(t) }}</option>
        </select>
        至
        <select v-model="to" aria-label="空闲结束时间" :disabled="!from">
          <option disabled :value="undefined">结束时间</option>
          <option v-for="t in ticks.filter(t => t > (from ?? 0))" :key="t" :value="t">{{ clock(t) }}</option>
        </select>
      </div>
      <el-button link type="primary" @click="reset">重置筛选</el-button>
    </div>
    <div v-if="best && best.free && !failed" class="match glass">
      <span>容量推荐　<strong>{{ best.room.name }}</strong> · {{ best.room.capacity }} 人 · {{ label(best.free) }}</span>
      <el-button type="primary" @click="reserve(best.room, best.free)">预约此时段</el-button>
    </div>
    <div class="legend">
      <strong>{{ rows.length }} 间</strong>
      <span v-for="(title, key) in states" :key="key"><i :class="key" />{{ title }}</span>
      <span><i class="blocked" />不可约</span>
      <el-button link type="primary" :loading="loading" @click="load">刷新</el-button>
    </div>
    <div v-if="failed" class="glass empty" role="alert">
      日程加载失败 <el-button link type="primary" @click="load">重试</el-button>
    </div>
    <div v-else-if="!rows.length" class="glass empty" role="status">
      {{ loading ? '正在加载日程…' : rooms.length ? '没有符合条件的会议室，请调整筛选或日期' : '暂无会议室' }}
    </div>
    <div v-else class="glass panel">
      <div class="help">
        <span>{{ hint || (touchDrag ? '拖动选时，关闭拖选后可横向滑动' : '点按空白预约 30 分钟，拖选以 15 分钟为单位') }}</span>
        <label><input v-model="touchDrag" type="checkbox">触屏拖选</label>
      </div>
      <div ref="board" class="board" tabindex="0" aria-label="会议室日程，可横向滚动">
        <div class="grid" :style="{ '--width': duration / (60 * minute) * 112 + 'px' }">
          <div class="row head">
            <div class="name">会议室 · 本地时间</div>
            <div ref="axis" class="axis">
              <span v-for="t in hours" :key="t" :style="{ left: position(t) + '%' }">{{ clock(t) }}</span>
              <b v-if="today" :style="{ left: position(now) + '%' }">{{ clock(now) }}</b>
            </div>
          </div>
          <div v-for="{ room, slots, free } in rows" :key="room.id" class="row">
            <button class="name" :disabled="!free" :title="[room.location, room.equipment, free && label(free)].filter(Boolean).join(' · ')"
              @click="free && reserve(room, free)">
              <strong>{{ room.name }}</strong>
              <small>{{ room.capacity }} 人 · {{ room.status === 'maintenance' ? '维护中' : room.need_approval ? '需审批' : '免审批' }}</small>
              <small>{{ room.location }} {{ room.equipment }}</small>
            </button>
            <div class="track" :class="{ drag: touchDrag }"
              @pointerdown="begin($event, room)" @pointermove="move($event, room)"
              @pointerup="finish($event, room)" @pointercancel="cancel" @lostpointercapture="cancel"
              @pointerleave="!anchor && cancel()" @contextmenu.prevent>
              <div class="blocked" :style="{ width: room.status === 'maintenance' ? '100%' : position(earliest(room, now)) + '%' }" />
              <div v-if="period" class="period" :style="span(period)" />
              <div v-for="s in slots" :key="s.id" class="slot" :class="s.status" :style="span(s)">
                {{ states[s.status] || '占用' }}<small>{{ label(s) }}</small>
              </div>
              <div v-if="preview?.room.id === room.id" class="selection" :style="span(preview)"
                :class="{ invalid: reason(room, preview, now) }" />
              <div v-if="today" class="line" :style="{ left: position(now) + '%' }" />
            </div>
          </div>
        </div>
      </div>
    </div>
    <RoomBooking v-if="booking" :room="booking.room" :initial-start="booking.start" :initial-end="booking.end"
      @close="booking = undefined; load()" />
  </section>
</template>

<style scoped>
.timeline { --accent:var(--el-color-primary); --edge:var(--line); font-size:14px; }
header,.dates,.times,.legend,.help,.match { display:flex; align-items:center; gap:10px; }
header,.help,.match { justify-content:space-between; }
header,.legend,.match { flex-wrap:wrap; }
header { margin-bottom:18px; }
h1 { margin:0; font-size:26px; }
button,select,input { color:inherit; font:inherit; }
.dates button:not(.el-button),select,input[type=date] { background:var(--field); border:1px solid var(--el-border-color); border-radius:9px; height:34px; padding:0 10px; cursor:pointer; }
button:enabled:hover,select:hover,input:hover { border-color:var(--accent); }
.dates button:not(.el-button) { font-size:21px; width:34px; }
option { background:var(--el-bg-color-overlay); }
.filters { display:grid; grid-template-columns:145px 1fr auto auto; gap:14px; align-items:center; padding:16px; }
.filters .el-input-number { width:100%; }
.match { margin-top:12px; padding:12px 16px; color:var(--accent); }
.legend,.help { font-size:13px; color:var(--el-text-color-secondary); }
.legend { margin:16px 4px; gap:12px; }
.legend button { margin-left:auto; }
i { display:inline-block; width:10px; height:10px; margin-right:5px; border-radius:3px; }
.pending { background:#efbd76; }
.approved { background:#92baff; }
.checked_in { background:var(--grid-checked); }
.completed { background:#96a6bd; }
.blocked { background:repeating-linear-gradient(135deg,var(--grid-stripe) 0 2px,transparent 2px 7px),var(--grid-blocked); }
.empty { padding:52px 12px; text-align:center; }
.panel { overflow:hidden; }
.help { padding:12px 16px; min-height:47px; }
.help label { white-space:nowrap; }
.help input { vertical-align:middle; accent-color:var(--accent); }
.board { overflow:auto; max-height:65vh; scrollbar-color:#7395a9 var(--grid-header); }
.grid { --room:185px; width:calc(var(--room) + var(--width)); font-variant-numeric:tabular-nums; }
.row { display:grid; grid-template-columns:var(--room) 1fr; border-top:1px solid var(--edge); }
.row:hover { background:var(--surface); }
.grid .name { position:sticky; left:0; z-index:2; padding:10px 14px; text-align:left; background:var(--grid-room); border:0; border-right:1px solid var(--edge); border-radius:0; height:auto; }
.name:enabled { cursor:pointer; }
.name:enabled:hover { color:var(--accent); }
.name strong,small { display:block; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
.name small { color:var(--el-text-color-secondary); margin-top:3px; }
.head { position:sticky; top:0; z-index:3; background:var(--grid-header); color:var(--el-text-color-secondary); font-size:12px; }
.axis,.track { position:relative; overflow:hidden; }
.axis span,.axis b { position:absolute; padding:3px 6px; top:7px; }
.axis b { background:var(--grid-now); color:var(--grid-now-text); border-radius:5px; transform:translateX(-50%); }
.track { min-height:78px; cursor:crosshair; user-select:none; touch-action:pan-x pan-y;
  background:linear-gradient(to right,var(--grid-hour) 1px,transparent 1px) 0 0/112px 100%,
    linear-gradient(to right,var(--grid-quarter) 1px,transparent 1px) 0 0/28px 100%; }
.track.drag { touch-action:pan-y; }
.track > div { position:absolute; top:0; bottom:0; pointer-events:none; }
.track .slot { top:10px; bottom:10px; overflow:hidden; white-space:nowrap; border-radius:7px; border:1px solid var(--grid-border); color:#102438; font-size:12px; padding:8px 0; text-indent:5px; min-width:3px; }
.slot small { margin-top:3px; font-size:11px; }
.period,.selection { background:var(--active); box-shadow:inset 0 0 0 1px var(--accent); }
.selection { background:var(--grid-selection); }
.invalid { background:rgba(235,66,97,.14); box-shadow:inset 0 0 0 1px var(--grid-now); }
.line { width:2px; background:var(--grid-now); }
@media(max-width:760px) {
  .filters { grid-template-columns: minmax(100px, 1fr) minmax(0, 1.6fr); padding:12px; gap:10px; }
  .times { grid-column:1 / -1; }
  .times select { flex:1; min-width:0; }
  .filters button { grid-column:1 / -1; }
  .grid { --room:110px; }
  .grid .name { padding:10px 7px; font-size:13px; }
  .head .name,.name small { font-size:11px; }
  .dates,.legend { gap:6px; }
  .dates input { min-width:0; padding:0 5px; }
  .help { padding:10px; font-size:12px; min-height:56px; }
}
</style>
