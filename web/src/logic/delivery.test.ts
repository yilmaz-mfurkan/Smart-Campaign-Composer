import { expect, test } from 'vitest'
import { messagesOf, totals } from './delivery'

const sms = { channel: 'sms' as const, paused_until: null, counts: { sent: 80, unknown: 4, failed: 3, skipped: 2, sending: 1, pending: 10 } }
const email = { channel: 'email' as const, paused_until: null, counts: { sent: 50, unknown: 1, failed: 0, skipped: 0, sending: 0, pending: 0 } }

test('all six numbers belong to the messages', () => {
  expect(messagesOf(sms)).toBe(100)
})
test('not confirmed is separate from failed and from accepted', () => {
  expect(totals([sms, email])).toEqual({ messages: 151, accepted: 130, remaining: 11, unknown: 5 })
})
test('nothing was sent yet', () => {
  expect(totals([])).toEqual({ messages: 0, accepted: 0, remaining: 0, unknown: 0 })
})
