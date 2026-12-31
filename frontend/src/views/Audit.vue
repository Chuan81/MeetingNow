<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { ElOption, ElSelect, ElPagination, ElLoadingDirective as vLoading } from 'element-plus'
import api from '../api'
import { useUserStore } from '../store/user'

interface AuditLog {
  id: number
  created_at: string
  username: string
  user_id: number
  method: string
  path: string
  code: number
}

const store = useUserStore()
const defaults = { username: '', resource: '', method: '', result: '' }
const filters = reactive({ ...defaults })
let applied = { ...defaults }
const items = ref<AuditLog[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const loading = ref(false)
const failed = ref(false)
let request = 0

async function load() {
  if (store.user?.role !== 'admin') return
  const current = ++request
  loading.value = true
  try {
    const { data } = await api.get<{ items: AuditLog[], total: number }>('/admin/audit', {
      params: { ...applied, page: page.value, page_size: pageSize },
    })
    if (request !== current) return
    items.value = data.items
    total.value = data.total
    failed.value = false
  } catch {
    if (request === current) failed.value = true
  } finally {
    if (request === current) loading.value = false
  }
}

function changePage(next: number) {
  page.value = next
  void load()
}

function search() {
  applied = { ...filters }
  changePage(1)
}

function reset() {
  Object.assign(filters, defaults)
  search()
}

onMounted(() => {
  void load()
  window.addEventListener('meetingnow:refresh', load)
})
onUnmounted(() => {
  ++request
  window.removeEventListener('meetingnow:refresh', load)
})
</script>

<template>
  <section v-if="store.user?.role === 'admin'" class="glass audit">
    <header>
      <h2>操作审计</h2>
      <span v-if="!failed">共 {{ total }} 条记录</span>
    </header>
    <form @submit.prevent="search">
      <el-input v-model.trim="filters.username" clearable placeholder="完整用户名" aria-label="操作者" />
      <el-select v-model="filters.resource" clearable placeholder="操作对象" aria-label="操作对象">
        <el-option label="会议室" value="rooms" />
        <el-option label="预约" value="bookings" />
      </el-select>
      <el-select v-model="filters.method" clearable placeholder="请求方法" aria-label="请求方法">
        <el-option v-for="method in ['POST','PUT','PATCH','DELETE']" :key="method" :value="method" />
      </el-select>
      <el-select v-model="filters.result" clearable placeholder="业务结果" aria-label="业务结果">
        <el-option label="成功" value="success" />
        <el-option label="失败" value="failure" />
      </el-select>
      <el-button type="primary" native-type="submit">查询</el-button>
      <el-button @click="reset">重置</el-button>
    </form>
    <div v-loading="loading" class="records">
      <p v-if="failed">审计记录加载失败 <el-button link type="primary" @click="load">重试</el-button></p>
      <p v-else-if="!items.length && !loading">暂无符合条件的记录</p>
      <template v-else>
        <div class="row headings">
          <span>操作时间</span><span>操作者</span><span>请求方法与路径</span><span>业务结果</span>
        </div>
        <div v-for="item in items" :key="item.id" class="row">
          <time :datetime="item.created_at">{{ new Date(item.created_at).toLocaleString('zh-CN', { hour12: false }) }}</time>
          <span>{{ item.username }} <small>#{{ item.user_id }}</small></span>
          <code><b>{{ item.method }}</b> {{ item.path }}</code>
          <span :class="{ error: item.code !== 0 }">{{ item.code === 0 ? '成功' : '失败' }} · {{ item.code }}</span>
        </div>
      </template>
    </div>
    <el-pagination v-if="!failed && total > pageSize" layout="prev, pager, next" :pager-count="5"
      :current-page="page" :page-size="pageSize" :total="total" @current-change="changePage" />
  </section>
  <p v-else>仅管理员可查看操作审计。</p>
</template>

<style scoped>
.audit { padding: clamp(14px, 3vw, 30px); font-size: 14px; }
header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 20px; }
h2 { margin: 0; }
header span, .headings, small, time { color: var(--el-text-color-secondary); }
form { display: grid; grid-template-columns: 1.4fr repeat(3, 1fr) auto auto; gap: 10px; }
form .el-button { margin: 0; }
.records { margin: 20px 0; min-height: 96px; }
.records p { text-align: center; padding: 32px 0; }
.row {
  display: grid; grid-template-columns: 180px 1fr 2fr 100px; gap: 12px;
  padding: 14px 0; align-items: center; border-bottom: 1px solid var(--line);
  overflow-wrap: anywhere;
}
code b, .row:not(.headings) > :last-child { color: var(--el-color-primary); }
.row:not(.headings) > .error:last-child { color: var(--danger); }
.el-pagination { justify-content: center; flex-wrap: wrap; }
@media (max-width: 800px) {
  form, .row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .headings { display: none; }
  time, code { grid-column: 1 / -1; }
  .row > :last-child { grid-area: 2 / 2; text-align: right; }
}
</style>
