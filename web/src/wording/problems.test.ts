import { expect, test } from 'vitest'
import { analysisErrorText, blockerText, errorText, generationErrorText, staleText, warningText } from './problems'
import { ApiError } from '../api/error'

test('a text that is too long says by how much and for how many', () => {
  const text = blockerText({ code: 'content_too_long', field: 'sms.body', meta: { limit: 160, longest: 172, over_by: 12, affected_recipients: 3 } })
  expect(text.title).toBe('12 characters over the limit')
  expect(text.detail).toBe('3 recipients · Longest SMS 172/160')
  expect(text.fixes.map((f) => f.do)).toEqual(['shorten', 'edit'])
})

test('one character and one recipient', () => {
  const text = blockerText({ code: 'content_too_long', field: 'email.subject', meta: { limit: 80, longest: 81, over_by: 1, affected_recipients: 1 } })
  expect([text.title, text.detail]).toEqual(['1 character over the limit', '1 recipient · Longest subject 81/80'])
})

test('missing meta never becomes a number', () => {
  for (const code of ['content_too_long', 'content_empty', 'unknown_variable', 'content_stale'])
    for (const text of [blockerText({ code, field: 'sms.body' }), blockerText({ code, field: 'sms.body', meta: { over_by: null, values: 'x' } })])
      expect(`${text.title} ${text.detail ?? ''}`).not.toMatch(/undefined|null|NaN|\b0\b/)
  expect(warningText({ code: 'large_audience', requires_acknowledgement: true }).title).toBe('This audience is very large')
})

test('an unknown code gets a general text with its field', () => {
  expect(blockerText({ code: 'something_new', field: 'sms.body' })).toEqual({ title: 'Something needs your attention', detail: 'It is about “sms.body”.', fixes: [] })
  expect(warningText({ code: 'something_new', requires_acknowledgement: false }).title).toBe('Something needs your attention')
  expect(analysisErrorText({ code: 'something_new' }).title).toBe('The brief could not be read')
  expect(generationErrorText({ code: 'something_new' }, 'sms')).toBe('Something went wrong.')
  expect(errorText(new ApiError(418, { code: 'something_new' })).title).toBe('Your last change is not saved')
  expect(errorText(new TypeError('x')).title).toBe('Your last change is not saved')
})

test('names of object members are no known codes', () => {
  expect(blockerText({ code: 'constructor' }).title).toBe('Something needs your attention')
  expect(analysisErrorText({ code: 'toString' }).title).toBe('The brief could not be read')
})

test('an offer warning names the offer, or says that there is none', () => {
  const warning = (code: string, offer?: number) => warningText({ code, field: 'email.body', requires_acknowledgement: false, meta: { offer } })
  expect(warning('offer_mismatch', 15).title).toBe('Check the percentage in the email')
  expect(warning('offer_mismatch', 0).title).toBe('The email mentions a percentage')
  expect(warning('offer_missing', 15).title).toBe('The email doesn’t mention the 15% offer')
})

test.each(['llm_error', 'invalid_output', 'timeout', 'interrupted'])('the failure %s has a text of its own', (code) => {
  expect(analysisErrorText({ code }).title).not.toBe(analysisErrorText({ code: 'internal_error' }).title)
  expect(generationErrorText({ code }, 'sms')).not.toBe(generationErrorText({ code: 'internal_error' }, 'sms'))
})

test('an outdated text says what changed since it was written', () => {
  expect(staleText('sms', ['tone'])).toBe('The tone changed after this SMS was written.')
  expect(staleText('email', ['audience', 'offer', 'message_goal'])).toBe('The audience, offer and message goal changed after this email was written.')
  // Nothing is invented for a change this version does not know.
  expect(staleText('sms', ['sender'] as never)).toBe('The audience or the message details changed after this SMS was written.')
  expect(staleText('sms', undefined)).toBe('The audience or the message details changed after this SMS was written.')
})
