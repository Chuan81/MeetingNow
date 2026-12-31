<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import request from '../api'
import { useRefresh } from '../useRefresh'

const props = defineProps<{
  initialStart?: number
  initialEnd?: number
  room: { id: number; name: string; min_advance_time: number; need_approval: boolean }
}>()
const emit = defineEmits<{ close: [] }>()
const visible = ref(true)
const title = ref('')
const weeks = ref(1)
const saving = ref(false)
const loading = ref(true)
const failed = ref(false)
const error = ref('')
const slots = ref<{ start: number; end: number }[]>([])
const minute = 60000
const earliest = () => Date.now() + props.room.min_advance_time * minute

// datetime-local 按浏览器本地时间显示，提交时再转换为 UTC。
function local(ms: number) {
  return new Date(ms - new Date(ms).getTimezoneOffset() * minute).toISOString().slice(0, 16)
}
const initial = props.initialStart ?? Math.ceil((earliest() + minute) / (15 * minute)) * 15 * minute
const start = ref(local(initial))
const end = ref(local(props.initialEnd ?? initial + 60 * minute))
const from = computed(() => Date.parse(start.value))
const to = computed(() => Date.parse(end.value))
const daySlots = computed(() => {
  if (!start.value) return []
  const first = new Date(start.value.slice(0, 10) + 'T00:00')
  const next = new Date(first)
  next.setDate(next.getDate() + 1)
  return slots.value.filter(slot => slot.end > first.getTime() && slot.start < next.getTime())
})
function range(slot: { start: number; end: number }) {
  const a = local(slot.start)
  const b = local(slot.end)
  return a.slice(5).replace('T', ' ') + ' 至 ' +
    (a.slice(0, 10) === b.slice(0, 10) ? b.slice(11) : b.slice(5).replace('T', ' '))
}
function validateTime() {
  if (!Number.isFinite(from.value) || !Number.isFinite(to.value)) return '请选择完整的开始和结束时间'
  if (to.value <= from.value) return '结束时间须晚于开始时间'
  if (from.value < earliest()) return '最早可预约 ' + local(Math.ceil(earliest() / minute) * minute).replace('T', ' ')
  if (weeks.value > 1 && to.value - from.value > 7 * 86400000) return '重复预约的时长不能超过一周'
  for (let i = 0; i < weeks.value; i++) {
    const offset = i * 7 * 86400000
    const conflict = slots.value.find(slot => slot.start < to.value + offset && slot.end > from.value + offset)
    if (conflict) return '与已占用时段冲突：' + range(conflict)
  }
  return ''
}
const warning = computed(validateTime)

async function refresh() {
  loading.value = true
  failed.value = false
  try {
    const { data } = await request.get<{ start_time: string; end_time: string }[]>(
      '/rooms/' + props.room.id + '/bookings',
    )
    slots.value = (data || []).map(item => ({
      start: Date.parse(item.start_time), end: Date.parse(item.end_time),
    })).sort((a, b) => a.start - b.start)
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(refresh)
useRefresh(() => { if (!saving.value) void refresh() })

function suggest() {
  const duration = to.value > from.value ? to.value - from.value : 60 * minute
  let candidate = Math.max(from.value || 0, Math.ceil((earliest() + minute) / minute) * minute)
  // Shift later weeks back onto week one before searching for a shared gap.
  const conflicts = Array.from({ length: weeks.value }, (_, i) => {
    const offset = i * 7 * 86400000
    return slots.value.map(slot => ({ start: slot.start - offset, end: slot.end - offset }))
  }).flat().sort((a, b) => a.start - b.start)
  for (const slot of conflicts) {
    if (slot.start >= candidate + duration) break
    if (slot.end > candidate) candidate = Math.ceil(slot.end / minute) * minute
  }
  start.value = local(candidate)
  end.value = local(candidate + duration)
  error.value = ''
}

async function submit() {
  if (loading.value || failed.value || saving.value) return
  error.value = title.value.trim() ? validateTime() : '请填写会议名称'
  if (error.value) return
  saving.value = true
  try {
    await request.post('/bookings', {
      room_id: props.room.id, repeat_weeks: weeks.value, title: title.value.trim(),
      start_time: new Date(from.value).toISOString(), end_time: new Date(to.value).toISOString(),
    })
    ElMessage.success(props.room.need_approval ? '预约已提交，等待审批' : '预约成功')
    visible.value = false
  } catch (reason) {
    const message = reason instanceof Error ? reason.message : ''
    error.value = message.includes('already booked') ? '该时段刚被占用，请调整时间。'
      : /[\u4e00-\u9fff]/.test(message) ? message : '提交未确认，请先在我的预约中核实，再重试。'
    await refresh()
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog v-model="visible" class="glass" title="预约会议室" width="min(520px, 94vw)" top="5vh"
    :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" @closed="emit('close')">
    <div class="booking" @input="error = ''">
      <strong>{{ room.name }}</strong>
      <div>{{ room.need_approval ? '需审批' : '免审批' }} · 至少提前 {{ room.min_advance_time }} 分钟 · 本地时间</div>
      <label>会议名称
        <el-input v-model="title" :disabled="saving" placeholder="请输入会议名称" />
      </label>
      <div class="times">
        <label>开始时间<input v-model="start" type="datetime-local" :disabled="saving" /></label>
        <label>结束时间<input v-model="end" type="datetime-local" :disabled="saving" /></label>
      </div>
      <div class="options">
        <el-button v-for="n in [30, 60, 90]" :key="n" :disabled="saving || !start"
          @click="end = local(from + n * minute); error = ''">{{ n }} 分钟</el-button>
      </div>
      <label>重复预约
        <select v-model.number="weeks" :disabled="saving">
          <option :value="1">仅本次</option>
          <option :value="2">每周一次，共 2 次</option>
          <option :value="3">每周一次，共 3 次</option>
        </select>
      </label>
      <small v-if="weeks > 1">从本次起每隔 168 小时预约一次。任一次冲突或超出额度，整组均不提交。</small>
      <div class="schedule" aria-live="polite">
        <span v-if="loading">正在核对占用时段…</span>
        <div v-else-if="failed">占用信息加载失败 <el-button link type="primary" @click="refresh">重试</el-button></div>
        <template v-else>
          <div class="options">
            <span>开始当天已占用</span>
            <el-button link type="primary" :disabled="saving" @click="suggest">查找可用时段</el-button>
          </div>
          <div v-if="!start">请先选择开始时间</div>
          <div v-else-if="!daySlots.length">当天暂无占用</div>
          <div v-else class="slots">
            <div v-for="slot in daySlots" :key="slot.start">{{ range(slot) }}</div>
          </div>
        </template>
      </div>
      <div v-if="error || warning" role="alert">{{ error || warning }}</div>
    </div>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="loading || failed || !!warning" @click="submit">
        {{ room.need_approval ? '提交审批' : '确认预约' }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.booking { display: grid; gap: 12px; color: var(--el-text-color-secondary); line-height: 1.6; overflow-wrap: anywhere; }
strong { font-size: 18px; color: var(--ink); }
.times { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr)); gap: 10px; }
label { display: grid; gap: 5px; color: var(--ink); min-width: 0; }
input, select, .schedule { background: var(--surface); border-radius: 10px; padding: 10px; }
option { background:var(--el-bg-color-overlay); }
input, select { color: var(--ink); border: 1px solid var(--el-border-color); width: 100%; min-width: 0; box-sizing: border-box; }
.options { display: flex; flex-wrap: wrap; gap: 8px; justify-content: space-between; }
.options .el-button { margin: 0; flex: auto; }
.schedule .el-button { flex: none; }
.slots { max-height: 104px; overflow: auto; font-variant-numeric: tabular-nums; }
[role="alert"] { color: var(--danger); }
</style>
