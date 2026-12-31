<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Location, Search, Clock, OfficeBuilding } from '@element-plus/icons-vue'
import request from '../api'
import { useRefresh } from '../useRefresh'
import { useUserStore } from '../store/user'
import RoomBooking from '../components/RoomBooking.vue'

const defaults = () => ({
  name: '', capacity: 10, location: '', equipment: '',
  need_approval: false, min_advance_time: 720,
})
type Room = ReturnType<typeof defaults> & { id: number; status: string }
const user = useUserStore()
const admin = computed(() => user.user?.role === 'admin')
const rooms = ref<Room[]>([])
const selected = ref<Room>()
const loading = ref(true)
const failed = ref(false)
const keyword = ref('')
const people = ref<number>()
const instant = ref(false)
const filtered = computed(() => {
  const query = keyword.value.trim().toLowerCase()
  return rooms.value.filter(room =>
    [room.name, room.location, room.equipment].join(' ').toLowerCase().includes(query)
    && room.capacity >= (people.value || 0)
    && (!instant.value || (!room.need_approval && room.status !== 'maintenance')))
})

function reset() {
  keyword.value = ''
  people.value = undefined
  instant.value = false
}

async function load() {
  loading.value = true
  failed.value = false
  try {
    rooms.value = (await request.get<Room[]>('/rooms')).data || []
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)
useRefresh(load)

const adding = ref(false)
const saving = ref(false)
const draft = ref(defaults())
const addError = ref('')
function openAdd() {
  draft.value = defaults()
  addError.value = ''
  adding.value = true
}

async function createRoom() {
  if (saving.value) return
  const room = draft.value
  if (!room.name.trim() || !(room.capacity >= 1) || !(room.min_advance_time >= 5)) {
    addError.value = '请填写名称、至少 1 人的容量和至少 5 分钟的提前量。'
    return
  }
  saving.value = true
  addError.value = ''
  try {
    await request.post('/rooms', { ...room, name: room.name.trim() })
    adding.value = false
    ElMessage.success('会议室已创建')
    reset()
    await load()
  } catch {
    addError.value = '创建失败，请检查名称是否重复或稍后重试。'
  } finally {
    saving.value = false
  }
}

const removing = ref<number>()
async function removeRoom(room: Room) {
  try {
    await ElMessageBox.confirm('确定删除「' + room.name + '」吗？删除后无法恢复。', '删除会议室', {
      confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning',
    })
  } catch {
    return
  }
  removing.value = room.id
  try {
    await request.delete('/rooms/' + room.id)
    rooms.value = rooms.value.filter(item => item.id !== room.id)
    ElMessage.success('会议室已删除')
  } catch {
    ElMessage.error('删除失败，请稍后重试')
  } finally {
    removing.value = undefined
  }
}
</script>

<template>
  <section class="rooms">
    <div class="row">
      <h1>会议室预约</h1>
      <el-button v-if="admin" type="primary" :disabled="loading" @click="openAdd">新增会议室</el-button>
    </div>
    <div class="glass panel filters">
      <el-input v-model="keyword" clearable :prefix-icon="Search" placeholder="搜索名称、地点或设备" aria-label="搜索会议室" />
      <el-input-number v-model="people" :min="1" :precision="0" controls-position="right" placeholder="参会人数" aria-label="参会人数" />
      <el-checkbox v-model="instant">仅看免审批</el-checkbox>
      <el-button link type="primary" @click="reset">重置筛选</el-button>
    </div>
    <div v-if="loading" class="glass panel" role="status">正在加载会议室…</div>
    <div v-else-if="failed" class="glass panel" role="alert">
      会议室加载失败 <el-button link type="primary" @click="load">重新加载</el-button>
    </div>
    <template v-else>
      <div class="row muted">
        <span aria-live="polite">共 {{ filtered.length }} 间会议室</span>
        <el-button link type="primary" :disabled="!!removing" @click="load">刷新列表</el-button>
      </div>
      <div v-if="!rooms.length" class="glass panel">暂无会议室，{{ admin ? '可点击上方按钮新增。' : '请联系管理员添加。' }}</div>
      <div v-else-if="!filtered.length" class="glass panel">
        没有符合条件的会议室 <el-button link type="primary" @click="reset">清空筛选</el-button>
      </div>
      <div v-else class="grid">
        <article v-for="room in filtered" :key="room.id" class="glass panel card">
          <div class="row">
            <h2><el-icon><OfficeBuilding /></el-icon> {{ room.name }}</h2>
            <span v-if="room.status === 'maintenance'" class="badge pending">维护中</span>
            <span v-else class="badge" :class="{ pending: room.need_approval }">{{ room.need_approval ? '需审批' : '免审批' }}</span>
          </div>
          <div class="muted"><el-icon><Location /></el-icon> {{ room.location || '地点未填写' }}</div>
          <div><b>{{ room.capacity }}</b> 人 · {{ room.equipment || '未登记设备' }}</div>
          <div class="muted"><el-icon><Clock /></el-icon> 至少提前 {{ room.min_advance_time % 60 ? room.min_advance_time + ' 分钟' : room.min_advance_time / 60 + ' 小时' }}</div>
          <div class="row actions">
            <RouterLink class="door-link" :to="'/door/' + room.id">门牌</RouterLink>
            <el-button v-if="admin" link type="danger" :disabled="!!removing" @click="removeRoom(room)">删除</el-button>
            <el-button type="primary" :disabled="room.status === 'maintenance' || removing === room.id" @click="selected = room">
              {{ room.status === 'maintenance' ? '暂停预约' : '查看时段并预约' }}
            </el-button>
          </div>
        </article>
      </div>
    </template>
    <RoomBooking v-if="selected" :room="selected" @close="selected = undefined" />
    <el-dialog class="glass" v-model="adding" title="新增会议室" width="min(460px, 94vw)" top="5vh"
      :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
      <el-form label-position="top" :disabled="saving" @submit.prevent="createRoom">
        <el-form-item label="会议室名称" required><el-input v-model="draft.name" maxlength="100" /></el-form-item>
        <el-form-item label="地点"><el-input v-model="draft.location" placeholder="楼栋、楼层、房间号" /></el-form-item>
        <el-form-item label="设备"><el-input v-model="draft.equipment" placeholder="例如投影仪、白板" /></el-form-item>
        <el-form-item label="容量（人）" required><el-input-number v-model="draft.capacity" :min="1" :precision="0" /></el-form-item>
        <el-form-item label="至少提前（分钟）" required><el-input-number v-model="draft.min_advance_time" :min="5" :precision="0" /></el-form-item>
        <el-checkbox v-model="draft.need_approval">预约需要审批</el-checkbox>
        <p v-if="addError" role="alert">{{ addError }}</p>
      </el-form>
      <template #footer>
        <el-button :disabled="saving" @click="adding = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="createRoom">创建</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.rooms {
  --el-dialog-border-radius: 14px;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  color: #fff;
  text-align: left;
  font-size: 14px;
  line-height: 1.6;
  color-scheme: dark;
}
.row { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
h1, h2 { margin: 0; color: inherit; font-weight: 650; letter-spacing: normal; }
h1 { font-size: 24px; }
h2 { font-size: 18px; line-height: 1.4; }
.panel { padding: 20px; border-radius: 14px; }
.filters { display: grid; grid-template-columns: 1fr 148px auto auto; align-items: center; gap: 16px; padding: 14px 18px; }
.filters .el-input-number { width: 100%; }
.filters .el-checkbox { margin: 0; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 16px; }
.card { display: flex; flex-direction: column; gap: 12px; overflow-wrap: anywhere; }
.card:hover { box-shadow: 0 0 0 1px var(--el-color-primary-light-5); }
.badge { flex: none; background: rgba(255,255,255,.06); color: var(--el-color-primary); font-size: 12px; border-radius: 20px; padding: 3px 10px; }
.pending { color: #ffd08a; background: rgba(255,255,255,.06); }
.muted { color: #b6c5d9; }
.el-icon { vertical-align: -2px; color: var(--el-color-primary); }
.door-link { color: var(--el-color-primary); text-decoration:none; }
.actions { border-top: 1px solid rgba(255,255,255,.12); padding-top: 14px; margin-top: auto; }
.actions .el-button:last-child { margin-left: auto; }
[role="alert"] { color: #ffabb1; }
@media (max-width: 700px) {
  .filters { grid-template-columns: 1fr auto; gap: 10px; }
  .filters .el-input { grid-column: 1 / -1; }
  .filters .el-button { grid-column: 1 / -1; }
  .panel { padding: 14px; }
  h1 { font-size: 21px; }
}
</style>
