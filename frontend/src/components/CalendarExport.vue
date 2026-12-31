<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { Calendar } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

interface Booking {
  id: number
  title: string
  start_time: string
  end_time: string
  status: string
  room?: { name: string }
}

const props = defineProps<{ bookings: Booking[] }>()
const now = ref(Date.now())
const timer = window.setInterval(() => { now.value = Date.now() }, 30000)
onUnmounted(() => window.clearInterval(timer))

const available = computed(() => props.bookings.filter(b => {
  const end = Date.parse(b.end_time)
  return ['approved', 'checked_in'].includes(b.status) &&
    end > now.value && Date.parse(b.start_time) < end
}))

function utc(date: Date) {
  return date.toISOString().replace(/[-:]/g, '').replace(/\.\d{3}Z$/, 'Z')
}

function escapeText(value: string) {
  return value.replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/g, '')
    .replace(/[\\;,]/g, '\\$&').replace(/\r\n?|\n/g, '\\n')
}

const encoder = new TextEncoder()
function fold(line: string) {
  let result = ''
  let bytes = 0
  // RFC 5545 的 75 字节上限包含续行开头的空格。
  for (const char of line) {
    const size = encoder.encode(char).length
    if (bytes + size > 75) {
      result += '\r\n '
      bytes = 1
    }
    result += char
    bytes += size
  }
  return result
}

function download() {
  now.value = Date.now()
  if (!available.value.length) return ElMessage.info('暂无可导出的预约')
  const stamp = utc(new Date(now.value))
  const lines = ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//MeetingNow//Bookings//ZH', 'CALSCALE:GREGORIAN']
  for (const b of available.value) {
    lines.push(
      'BEGIN:VEVENT',
      'UID:booking-' + b.id + '@' + window.location.hostname,
      'DTSTAMP:' + stamp,
      'DTSTART:' + utc(new Date(b.start_time)),
      'DTEND:' + utc(new Date(b.end_time)),
      'SUMMARY:' + escapeText(b.title || '会议'),
      'LOCATION:' + escapeText(b.room?.name || ''),
      'STATUS:CONFIRMED',
      'END:VEVENT',
    )
  }
  lines.push('END:VCALENDAR')
  const file = new Blob([lines.map(fold).join('\r\n') + '\r\n'], { type: 'text/calendar;charset=utf-8' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(file)
  link.download = 'MeetingNow-' + stamp.slice(0, 8) + '.ics'
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
</script>

<template>
  <el-button type="primary" plain :icon="Calendar" :disabled="!available.length"
    title="导出尚未结束的已通过、已签到预约（ICS）" @click="download">
    导出日历（{{ available.length }}）
  </el-button>
</template>
