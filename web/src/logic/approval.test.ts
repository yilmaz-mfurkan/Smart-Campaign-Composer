import { describe, expect, test } from 'vitest'
import type { Problem, Warning } from '../api/types'
import { approvalHold, approvalRequest, type ApprovalInput, joinMissing } from './approval'
import { reviewCampaign } from '../dev/fixtures'

const large: Warning = { code: 'large_audience', field: 'audience', requires_acknowledgement: true }
const input = (i: Partial<ApprovalInput> = {}): ApprovalInput => ({
  blockers: [], warnings: [], acknowledged: [], saving: false, unsaved: false, asking: [], ...i,
})
const subject: Problem = { code: 'content_too_long', field: 'email.subject', meta: { over_by: 1 } }

describe('approval', () => {
  test('is available without blockers and open work', () => {
    expect(approvalHold(input())).toBeNull()
  })
  test('any blocker prevents it, also one that the UI does not know', () => {
    expect(approvalHold(input({ blockers: [subject] }))).toEqual({ kind: 'problems', problems: [subject] })
    expect(approvalHold(input({ blockers: [{ code: 'something_new' }] }))?.kind).toBe('problems')
  })
  test('an open question about replacing a text does not hide its blocker', () => {
    expect(approvalHold(input({ blockers: [subject], asking: ['email'] }))?.kind).toBe('problems')
  })
  test('an open question alone prevents it', () => {
    expect(approvalHold(input({ asking: ['sms'] }))).toEqual({ kind: 'asking', channels: ['sms'] })
  })
  test('writing is no issue to fix, but a real problem is named first', () => {
    const writing: Problem = { code: 'generation_in_progress', field: 'sms' }
    expect(approvalHold(input({ blockers: [writing] }))).toEqual({ kind: 'writing', channels: ['sms'] })
    expect(approvalHold(input({ blockers: [writing, subject] }))).toEqual({ kind: 'problems', problems: [subject] })
  })
  test('every warning that requires it must be accepted, also an unknown one', () => {
    expect(approvalHold(input({ warnings: [large] }))?.kind).toBe('acknowledge')
    expect(approvalHold(input({ warnings: [large], acknowledged: ['large_audience'] }))).toBeNull()
    const unknown: Warning = { code: 'something_new', requires_acknowledgement: true }
    expect(approvalHold(input({ warnings: [large, unknown], acknowledged: ['large_audience'] }))).toEqual({ kind: 'acknowledge', warnings: [unknown] })
  })
  test('other warnings do not matter', () => {
    expect(approvalHold(input({ warnings: [{ code: 'offer_missing', field: 'sms.body', requires_acknowledgement: false }] }))).toBeNull()
  })
  test('nothing may be unsaved or being saved', () => {
    expect(approvalHold(input({ saving: true }))?.kind).toBe('saving')
    expect(approvalHold(input({ unsaved: true }))?.kind).toBe('unsaved')
  })
})

describe('the request', () => {
  test('contains everything that is on the screen', () => {
    const c = reviewCampaign()
    expect(approvalRequest(c, [])).toEqual({
      version: c.version, snapshot_id: c.snapshot!.id, acknowledged: [], rule: c.rule, intent: c.intent,
      channels: ['sms', 'email'],
      messages: { sms: c.channels[0]!.message, email: c.channels[1]!.message },
    })
  })
  test('leaves out a channel that is off, because its text is not shown', () => {
    const c = reviewCampaign()
    c.channels[0]!.selected = false
    const request = approvalRequest(c, [])
    expect(request.channels).toEqual(['email'])
    expect(Object.keys(request.messages)).toEqual(['email'])
  })
  test('accepts only warnings that require it, because an additional one is an error', () => {
    const c = { ...reviewCampaign(), warnings: [large] }
    expect(approvalRequest(c, ['large_audience', 'offer_missing']).acknowledged).toEqual(['large_audience'])
    expect(approvalRequest(reviewCampaign(), ['large_audience']).acknowledged).toEqual([])
  })
})

test('an email without any text is one issue, because one text solves both blockers', () => {
  const missing = (field: string) => ({ code: 'content_missing', field })
  const all = [missing('sms.body'), missing('email.subject'), missing('email.body')]
  expect(joinMissing(all)).toEqual([missing('sms.body'), missing('email')])
  // Only a missing subject stays a missing subject.
  expect(joinMissing([missing('email.subject')])).toEqual([missing('email.subject')])
  const stale = { code: 'content_stale', field: 'email' }
  expect(joinMissing([stale, missing('email.body')])).toEqual([stale, missing('email.body')])
})
