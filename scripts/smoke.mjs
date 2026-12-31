// Node 18+ | node scripts/smoke.mjs http://127.0.0.1:8080/api --fresh-db
// Use a disposable new database. Registration writes before we can check the first role.
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';

const [, , address, confirmation] = process.argv;
assert(process.argv.length === 4 && confirmation === '--fresh-db',
  'Confirm a new disposable database: node scripts/smoke.mjs http://127.0.0.1:8080/api --fresh-db');
const url = new URL(address);
assert(['http:', 'https:'].includes(url.protocol) &&
  ['127.0.0.1', '[::1]', 'localhost'].includes(url.hostname) &&
  !url.username && !url.password && !url.search && !url.hash &&
  ['/', '/api', '/api/'].includes(url.pathname), 'Expected a local MeetingNow API URL');
if (url.hostname === 'localhost') url.hostname = '127.0.0.1';

async function request(method, path, token, body) {
  const response = await fetch(`${url.origin}/api${path}`, {
    method,
    redirect: 'error',
    signal: AbortSignal.timeout(10000),
    headers: {
      ...(token && { Authorization: `Bearer ${token}` }),
      ...(body && { 'Content-Type': 'application/json' }),
    },
    body: JSON.stringify(body),
  });
  const result = await response.json();
  // MeetingNow can return application errors inside HTTP 200.
  assert(response.ok || response.status === result.code, `${method} ${path}: HTTP ${response.status}`);
  return result;
}

async function success(method, path, token, body) {
  const { code, msg, data } = await request(method, path, token, body);
  assert.equal(code, 0, `${method} ${path}: ${code} ${msg}`);
  return data;
}

async function register(role, id) {
  const username = `smoke_${role}`;
  const password = randomUUID();
  const user = await success('POST', '/users/register', null, {
    username, password, email: `${username}@example.test`,
  });
  assert.equal(user.id, id, 'Expected a fresh database');
  assert.equal(user.role, role);
  const session = await success('POST', '/users/login', null, { username, password });
  assert.equal(session.user.id, id);
  assert.equal(session.user.role, role);
  assert(session.token);
  return session.token;
}

const admin = await register('admin', 1);
assert.deepEqual(await success('GET', '/rooms', admin), [], 'Expected no rooms');
const employee = await register('employee', 2);
const room = await success('POST', '/rooms', admin, {
  name: 'MeetingNow Smoke', capacity: 4, need_approval: true, min_advance_time: 5,
});
assert.equal(room.need_approval, true);

const start = Date.now() + 86400000;
const slot = {
  room_id: room.id,
  title: 'Concurrent reservation',
  start_time: new Date(start).toISOString(),
  end_time: new Date(start + 3600000).toISOString(),
};
const users = [admin, employee];
const results = await Promise.all(users.map(token => request('POST', '/bookings', token, slot)));
assert.deepEqual(results.map(r => r.code).sort((a, b) => a - b), [0, 409],
  'Expected one reservation and one conflict');
const winner = results.findIndex(r => r.code === 0);
const booking = results[winner].data;
assert.equal(booking.user_id, winner + 1);
assert.equal(booking.room_id, room.id);
assert.equal(booking.status, 'pending');

async function verify(status) {
  const rows = await success('GET', '/bookings', admin);
  assert.equal(rows.length, 1, 'Expected exactly one stored reservation');
  assert.equal(rows[0].id, booking.id);
  assert.equal(rows[0].status, status);
}

await verify('pending');
await success('PUT', `/bookings/${booking.id}/approve`, admin, { status: 'approved' });
await verify('approved');
await success('PUT', `/bookings/${booking.id}/cancel`, users[winner]);
await verify('cancelled');
const soon = Date.now() + 15 * 60000;
const next = await success('POST', '/bookings', employee, {
  ...slot, start_time: new Date(soon).toISOString(), end_time: new Date(soon + 3600000).toISOString(),
});
const approve = `/bookings/${next.id}/approve`;
assert.equal((await request('PUT', approve, employee, { status: 'approved' })).code, 403);
await success('PUT', approve, admin, { status: 'approved' });
await success('PUT', `/bookings/${next.id}/checkin`, employee);
const occupied = await success('GET', `/rooms/${room.id}/bookings`, admin);
assert.deepEqual(occupied.map(b => b.status), ['checked_in']);
assert(!('title' in occupied[0]) && !('user_id' in occupied[0]));
assert.equal((await request('POST', '/bookings', admin, {
  ...slot, start_time: next.start_time, end_time: next.end_time,
})).code, 409);
console.log('MeetingNow smoke passed');
