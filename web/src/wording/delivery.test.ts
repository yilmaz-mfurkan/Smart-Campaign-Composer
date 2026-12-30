import { expect, test } from 'vitest'
import { pausedText } from './delivery'
import { time } from './format'

const counts = { sent: 0, unknown: 0, failed: 0, skipped: 0, sending: 0, pending: 1 }
const now = Date.now()
const until = (ms: number) => pausedText({ channel: 'sms', counts, paused_until: new Date(now + ms).toISOString() }, now)

test('a pause names the time, or that it is short', () => {
  expect(until(5 * 60_000)).toBe(`SMS is paused. It can resume at ${time(new Date(now + 5 * 60_000).toISOString())}.`)
  expect(until(59_000)).toBe('SMS is paused. It can resume in less than a minute.')
  expect(until(-1000)).toBe('SMS is paused. It can resume in less than a minute.')
})
