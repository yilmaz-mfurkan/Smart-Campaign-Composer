import { expect, test } from 'vitest'
import { ApiError } from '../api/error'
import type { Action, Campaign } from '../api/types'
import { reviewCampaign } from '../dev/fixtures'
import { isSaved, wasSaved } from './conflict'

const c = reviewCampaign()
const rule = c.rule!, intent = c.intent!
const has = (action: Action, campaign: Campaign = c) => isSaved(campaign, action)

test('a rule is the same in another order, because the database changes it', () => {
  const [cart, city, spent] = rule.conditions!
  expect(has({ type: 'edit', version: 1, rule: { conditions: [spent!, cart!, city!], scope: 'SEGMENT' } })).toBe(true)
  const two = reviewCampaign({ rule: { scope: 'SEGMENT', conditions: [{ type: 'city', in: ['Ankara', 'İzmir'] }] } })
  expect(has({ type: 'edit', version: 1, rule: { scope: 'SEGMENT', conditions: [{ type: 'city', in: ['İzmir', 'Ankara'] }] } }, two)).toBe(true)
})
test('a different value, a missing condition and another scope are a conflict', () => {
  const [cart, city, spent] = rule.conditions!
  expect(has({ type: 'edit', version: 1, rule: { scope: 'SEGMENT', conditions: [{ ...cart!, within_days: 31 }, city!, spent!] } })).toBe(false)
  expect(has({ type: 'edit', version: 1, rule: { scope: 'SEGMENT', conditions: [cart!, city!] } })).toBe(false)
  expect(has({ type: 'edit', version: 1, rule: { scope: 'ALL_CUSTOMERS', conditions: [] } })).toBe(false)
  expect(has({ type: 'edit', version: 1, rule: { scope: 'SEGMENT', conditions: [cart!, city!, { type: 'total_spent', max: 1000 }] } })).toBe(false)
})
test('all customers have no conditions, whether the list is empty or missing', () => {
  const all = reviewCampaign({ rule: { scope: 'ALL_CUSTOMERS', conditions: [] } })
  expect(has({ type: 'edit', version: 1, rule: { scope: 'ALL_CUSTOMERS' } }, all)).toBe(true)
})
test('details are compared as the server stores them', () => {
  expect(has({ type: 'edit', version: 1, intent: { ...intent, message_goal: `  ${intent.message_goal.replace(' ', '  \n')} `.normalize('NFD') } })).toBe(true)
  expect(has({ type: 'edit', version: 1, intent: { ...intent, tone: 'formal' } })).toBe(false)
  expect(has({ type: 'edit', version: 1, intent: { ...intent, offer: { type: 'none' } } })).toBe(false)
})
test('one of two values is not enough', () => {
  expect(has({ type: 'edit', version: 1, rule, intent: { ...intent, tone: 'formal' } })).toBe(false)
  expect(has({ type: 'edit', version: 1, rule, intent }, reviewCampaign({ rule: null }))).toBe(false)
})
test('a text must be exactly the same', () => {
  const email = c.channels[1]!.message!
  expect(has({ type: 'save_message', version: 1, channel: 'email', message: { ...email } })).toBe(true)
  expect(has({ type: 'save_message', version: 1, channel: 'email', message: { ...email, subject: 'x' } })).toBe(false)
  expect(has({ type: 'save_message', version: 1, channel: 'sms', message: { body: `${c.channels[0]!.message!.body} ` } })).toBe(false)
})
test('a selection of channels', () => {
  expect(has({ type: 'select_channels', version: 1, channels: ['email', 'sms'] })).toBe(true)
  expect(has({ type: 'select_channels', version: 1, channels: ['sms'] })).toBe(false)
})
test('answers are in the history', () => {
  const submission = c.history[0]!.submission
  expect(has({ type: 'answer', version: 1, submission: structuredClone(submission) })).toBe(true)
  expect(has({ type: 'answer', version: 1, submission: { ...submission, answers: [{ question: 'q1', text: 'other' }] } })).toBe(false)
  expect(has({ type: 'answer', version: 1, submission: { ...submission, clarification_id: 'other' } })).toBe(false)
})
test('work that was started leaves no trace that proves it', () => {
  expect(has({ type: 'count_again', version: 1 })).toBe(false)
  expect(has({ type: 'write', version: 1, channel: 'sms', shorten: false })).toBe(false)
  expect(has({ type: 'analyze', version: 1 })).toBe(false)
})

test('only an outdated screen can mean that the change was saved', () => {
  const action: Action = { type: 'save_message', version: 1, channel: 'sms', message: c.channels[0]!.message! }
  const error = (code: string, campaign?: Campaign) => new ApiError(409, { code }, campaign)
  expect(wasSaved(error('version_conflict', c), action)).toBe(true)
  // The text on the screen is the stored one, but it is about to be replaced.
  expect(wasSaved(error('generation_in_progress', c), action)).toBe(false)
  expect(wasSaved(error('version_conflict'), action)).toBe(false)
})
