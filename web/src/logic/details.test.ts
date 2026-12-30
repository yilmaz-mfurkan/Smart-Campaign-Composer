import { expect, test } from 'vitest'
import type { Intent } from '../api/types'
import { toDetailsDraft, toIntent } from './details'

const intent: Intent = { offer: { type: 'percent', value: 30 }, tone: 'friendly', language: 'tr', message_goal: 'Sepeti hatırlat' }

test('an intent comes back unchanged', () => {
  expect(toIntent(toDetailsDraft(intent))).toEqual({ intent, problems: {} })
  const none: Intent = { ...intent, offer: { type: 'none' } }
  expect(toIntent(toDetailsDraft(none))).toEqual({ intent: none, problems: {} })
})
test('nothing is chosen for the marketer in a manual entry', () => {
  expect(toIntent(toDetailsDraft(null))).toEqual({
    intent: null,
    problems: { 'intent.offer': { code: 'missing_value' }, 'intent.tone': { code: 'missing_value' }, 'intent.language': { code: 'missing_value' }, 'intent.message_goal': { code: 'missing_value' } },
  })
})
test('a percentage must be a whole number, and its limits are left to the server', () => {
  for (const percent of ['', '12.5', '%30', '3 0'])
    expect(toIntent({ ...toDetailsDraft(intent), percent }).problems).toEqual({ 'intent.offer.value': { code: 'not_whole' } })
  expect(toIntent({ ...toDetailsDraft(intent), percent: '101' }).intent?.offer.value).toBe(101)
})
test('the percentage is not sent without an offer', () => {
  expect(toIntent({ ...toDetailsDraft(intent), offer: 'none' }).intent?.offer).toEqual({ type: 'none' })
})
