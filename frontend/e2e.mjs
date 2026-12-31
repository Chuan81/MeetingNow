// Run only against a new local database. Registers the first administrator.
import { chromium } from 'playwright-core'
import { randomUUID } from 'node:crypto'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const [origin, flag] = process.argv.slice(2)
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin) && flag === '--fresh-db')
const password = randomUUID()
async function post(path, body, token) {
  const res = await fetch(origin + '/api/' + path, {
    method: 'POST', redirect: 'error', headers: {
      'Content-Type': 'application/json', ...(token && { Authorization: 'Bearer ' + token }),
    }, body: JSON.stringify(body),
  })
  const reply = await res.json()
  assert.equal(reply.code, 0, path + ': ' + reply.msg)
  return reply.data
}
async function account(username, role) {
  const credentials = { username, password }
  const user = await post('users/register', { ...credentials, email: username + '@example.test' })
  assert.equal(user.role, role)
  return (await post('users/login', credentials)).token
}
const admin = await account('manager', 'admin')
const employee = await account('employee', 'employee')
const room = await post('rooms', { name: '云杉', capacity: 8, min_advance_time: 5, equipment: '投影仪', location: 'A 座 301' }, admin)
const browser = await chromium.launch({ channel: process.platform === 'win32' ? 'msedge' : 'chrome' })
const errors = []
async function login(name, path) {
  const context = await browser.newContext({ locale: 'zh-CN', timezoneId: 'Asia/Shanghai' })
  const p = await context.newPage()
  p.setDefaultTimeout(12000)
  p.on('pageerror', e => errors.push(e.message))
  const ready = p.waitForEvent('websocket', ws => ws.url().endsWith('/api/events'))
    .then(ws => ws.waitForEvent('framereceived', frame => frame.payload === 'ready'))
  await p.goto(origin + path)
  if (name === 'manager') {
    await p.getByRole('button', { name: '切换到浅色主题' }).click()
    await p.reload()
    await p.getByRole('button', { name: '切换到深色主题' }).waitFor()
    assert.equal(await p.locator('html').evaluate(el => getComputedStyle(el).colorScheme), 'light')
  }
  await p.locator('input[autocomplete=username]').fill(name)
  await p.locator('input[type=password]').fill(password)
  await p.getByRole('button', { name: '登录' }).click()
  await Promise.all([ready, p.waitForURL(origin + path)])
  return p
}
try {
  const manager = await login('manager', '/overview')
  await manager.getByText('数据驾驶舱', { exact: true }).waitFor()
  await manager.goto(origin + '/door/' + room.id)
  await manager.getByAltText('云杉签到二维码').waitFor()
  const mobile = await login('employee', '/scan/' + room.id)
  await mobile.setViewportSize({width: 390, height: 844})
  await mobile.getByText('该会议室暂无可签到的预约').waitFor()
  // A different HTTP client creates the booking. The scan page must update over WS.
  const now = Date.now()
  await post('bookings', { room_id: room.id, title: '实时签到',
    start_time: new Date(now + 900000), end_time: new Date(now + 3600000) }, employee)
  await mobile.getByRole('button', { name: '签到', exact: true }).click()
  await mobile.getByRole('button', { name: '确认签到', exact: true }).click()
  await mobile.getByText('「实时签到」签到成功').waitFor()
  assert.equal(await mobile.evaluate(() => document.documentElement.scrollWidth), 390)
  await manager.goto(origin + '/timeline')
  await manager.locator('.track').first().waitFor()
  await manager.getByLabel('后一天').click()
  const track = manager.locator('.track').first()
  await track.waitFor()
  await manager.getByPlaceholder('参会人数').fill('5')
  await manager.getByText(/容量推荐/).first().waitFor()
  await manager.locator('.board').evaluate(el => { el.scrollLeft = 800 })
  const rect = await track.boundingBox()
  const x = rect.x + rect.width * 10 / 24 + 2
  const y = rect.y + rect.height / 2
  await manager.mouse.move(x, y)
  await manager.mouse.down()
  await manager.mouse.move(x + 102, y, { steps: 8 })
  await manager.mouse.up()
  await manager.getByPlaceholder('请输入会议名称').fill('每周设计评审')
  await manager.locator('.booking select').selectOption('2')
  await manager.getByRole('button', { name: '确认预约' }).click()
  await manager.locator('.slot.approved').waitFor()
  await manager.getByRole('link', { name: '我的预约' }).click()
  const download = manager.waitForEvent('download')
  await manager.getByRole('button', { name: /导出日历.*2/ }).click()
  const calendar = await readFile(await (await download).path(), 'utf8')
  assert.equal(calendar.match(/BEGIN:VEVENT/g)?.length, 2)
  assert(calendar.includes('SUMMARY:每周设计评审'))
  await manager.getByRole('link', { name: '审计', exact: true }).click()
  await manager.getByText('/api/bookings', { exact: false }).first().waitFor()
  const second = await manager.context().newPage()
  await second.goto(origin + '/rooms')
  await second.getByRole('button', { name: '切换到深色主题' }).waitFor()
  await manager.getByRole('button', { name: '切换到深色主题' }).click()
  await second.getByRole('button', { name: '切换到浅色主题' }).waitFor()
  assert.equal(await second.locator('html').evaluate(el => getComputedStyle(el).colorScheme), 'dark')
  await mobile.getByRole('button', { name: '切换到浅色主题' }).click()
  await mobile.getByRole('button', { name: '切换到深色主题' }).waitFor()
  assert.equal(await mobile.evaluate(() => document.documentElement.scrollWidth), 390)
  assert.deepEqual(errors, [])
  console.log('Browser smoke passed: dashboard, QR, authenticated WS, check-in, timeline drag, recurrence, ICS, audit, theme persistence and sync')
} finally {
  await browser.close()
}
