import { describe, expect, test } from 'vitest'
import type { Condition, Option, Question } from '../api/types'
import { answerText, optionText, questionText } from './questions'

const city: Condition = { type: 'city', in: ['Ankara'] }
const changed = (earlier: Option, later: Option): Question => ({
  id: 'changed', kind: 'audience', code: 'conditions_changed', options: [earlier, later], recommended: null,
})
const plain = (parts: { text: string }[] | undefined) => parts?.map((p) => p.text).join('')

describe('a changed audience', () => {
  const without = changed({ id: 'earlier', code: 'keep_earlier', conditions: [city] }, { id: 'new', code: 'use_new', conditions: [] })

  test('a side without conditions says "without" and not "all customers"', () => {
    const text = optionText(without, without.options[1]!)
    expect(text.label).toBe('Use the new audience')
    expect(plain(text.sentence)).toBe('Without Ankara')
    expect(JSON.stringify(text)).not.toContain('All customers')
  })
  test('also if the list is missing', () => {
    const q = changed({ id: 'earlier', code: 'keep_earlier' }, { id: 'new', code: 'use_new', conditions: [city] })
    expect(plain(optionText(q, q.options[0]!).sentence)).toBe('Without Ankara')
  })
  test('only the code means all customers, on either side', () => {
    const all: Option = { id: 'all', code: 'all_customers' }
    const earlier = changed(all, { id: 'new', code: 'use_new', conditions: [city] })
    expect(optionText(earlier, earlier.options[0]!)).toMatchObject({ label: 'All customers', tag: 'Earlier' })
    const later = changed({ id: 'earlier', code: 'keep_earlier', conditions: [city] }, all)
    expect(optionText(later, later.options[1]!)).toMatchObject({ label: 'All customers', tag: 'New' })
  })
})

test('a question of the AI keeps its own text and quote', () => {
  const q: Question = { id: 'q1', kind: 'audience', text: 'How recent?', quote: 'recently', options: [{ id: 'a', label: 'Last 30 days', detail: 'More.' }], recommended: null }
  expect(questionText(q)).toEqual({ heading: 'How recent?', about: 'About “recently” in your brief.' })
  expect(optionText(q, q.options[0]!)).toMatchObject({ label: 'Last 30 days', detail: 'More.' })
})

test('unknown codes get a general text', () => {
  // Newer than this contract.
  const q = { id: 'x', kind: 'x', code: 'something_new', options: [{ id: 'y', code: 'something_new' }, { id: 'z', conditions: [city] }], recommended: null } as unknown as Question
  expect(questionText(q).heading).toBe('One more question about your campaign')
  expect(optionText(q, q.options[0]!).label).toBe('Option 1')
  expect(optionText(q, q.options[1]!)).toMatchObject({ label: 'Option 2', sentence: [{ text: 'Ankara', strong: true }] })
})

test('every criterion that cannot be used is quoted as written', () => {
  const q: Question = { id: 'unsupported', kind: 'unsupported', code: 'criteria_not_supported', criteria: ['kadın müşterilere', 'VIP'], options: [], recommended: null }
  expect(questionText(q).about).toBe('We can’t select customers by “kadın müşterilere” or “VIP”.')
})

test('the history shows own texts, options and a rule set by hand', () => {
  const q: Question = { id: 'q1', kind: 'audience', text: 'How recent?', options: [{ id: 'a', label: 'Last 30 days' }], recommended: null }
  const submission = { clarification_id: 'c', answers: [{ question: 'q1', text: 'En az 2.000 TL' }] }
  expect(answerText(q, submission)).toBe('“En az 2.000 TL”')
  expect(answerText(q, { ...submission, answers: [{ question: 'q1', option: 'a' }] })).toBe('Last 30 days')
  expect(answerText(q, { ...submission, answers: [], rule: { scope: 'SEGMENT', conditions: [city] } })).toBe('You set the audience: Ankara')
  expect(answerText(q, { ...submission, answers: [] })).toBe('No answer')
})
