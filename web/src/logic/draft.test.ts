import { expect, test } from 'vitest'
import type { ContentDelta, Draft } from '../api/types'
import { applyDelta } from './draft'

const draft = (): Draft => ({ generation_id: 'g1', last_seq: 2, text: { body: 'Mer' } })
const delta = (d: Partial<ContentDelta> = {}): ContentDelta => ({
  channel: 'sms', generation_id: 'g1', seq: 3, field: 'body', text: 'haba', ...d,
})

test('the next piece is added, and the old draft stays as it was', () => {
  const before = draft()
  const after = applyDelta('generating', before, delta())
  expect(after).toEqual({ result: 'added', draft: { generation_id: 'g1', last_seq: 3, text: { body: 'Merhaba' } } })
  expect(before.last_seq).toBe(2)
})

test('subject and body of an email share one sequence', () => {
  const first = applyDelta('generating', { generation_id: 'g1', last_seq: 0, text: {} }, delta({ seq: 1, field: 'subject', text: 'Yeni' }))
  if (first.result !== 'added') throw new Error(first.result)
  const second = applyDelta('generating', first.draft, delta({ seq: 2, text: 'Merhaba' }))
  expect(second).toMatchObject({ result: 'added', draft: { last_seq: 2, text: { subject: 'Yeni', body: 'Merhaba' } } })
})

test('a piece that is already in the text is ignored', () => {
  expect(applyDelta('generating', draft(), delta({ seq: 2 })).result).toBe('ignored')
  expect(applyDelta('generating', draft(), delta({ seq: 1 })).result).toBe('ignored')
})

test('a gap is reported, so that the connection is opened again', () => {
  expect(applyDelta('generating', draft(), delta({ seq: 4 })).result).toBe('gap')
})

test('a piece of another generation is ignored, also if it would be a gap', () => {
  expect(applyDelta('generating', draft(), delta({ generation_id: 'g0', seq: 9 })).result).toBe('ignored')
})

test('nothing is added to a channel that is not writing', () => {
  for (const status of ['empty', 'ready', 'incomplete', 'failed'] as const)
    expect(applyDelta(status, draft(), delta()).result).toBe('ignored')
  expect(applyDelta('generating', null, delta()).result).toBe('ignored')
})
