// Go may report the same block from multiple test binaries with -coverpkg.
import { readFileSync, appendFileSync } from 'node:fs'

const [mode, ...lines] = readFileSync(process.argv[2], 'utf8').trim().split(/\r?\n/)
if (!mode.startsWith('mode: ')) throw Error('Expected a Go coverage profile')
const blocks = new Map()
for (const line of lines) {
  const match = /^(.+:\d+\.\d+,\d+\.\d+) (\d+) (\d+)$/.exec(line)
  if (!match) throw Error('Invalid coverage block: ' + line)
  const [, key, size, count] = match
  const covered = Number(count) > 0 || blocks.get(key)?.covered
  blocks.set(key, { size: Number(size), covered })
}

function check(label, minimum, pattern) {
  let total = 0, hits = 0
  for (const [key, { size, covered }] of blocks) {
    if (!pattern.test(key)) continue
    total += size
    if (covered) hits += size
  }
  if (!total) throw Error('No statements found for ' + label)
  const message = `${label}: ${hits}/${total} statements, ${(100 * hits / total).toFixed(2)}% (minimum ${minimum}%)`
  console.log(message)
  if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, '- ' + message + '\n')
  if (100 * hits < minimum * total) process.exitCode = 1
}

check('Backend', 80, /./)
check('Booking handler', 90, /\/api\/booking_handler\.go:/)
