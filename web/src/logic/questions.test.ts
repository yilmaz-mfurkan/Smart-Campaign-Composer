import { describe, expect, test } from 'vitest'
import type { Clarification, CombinationCount, Question, Round } from '../api/types'
import {
  answersOf, countOf, firstOpen, initialSelection, isConfirmation, openQuestions, ownTextAllowed, unsentTexts, type Selection,
} from './questions'

const question = (q: Partial<Question> & { id: string }): Question => ({
  kind: 'audience', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], recommended: null, ...q,
})
const recommended = { option: 'a', reason: 'Because', quote: '' }
const clarification = (questions: Question[], own_text_allowed = true): Clarification => ({
  id: 'c1', round: 1, own_text_allowed, conditions: [], assumptions: [], channels: ['sms', 'email'],
  intent: { offer: { type: 'none' }, tone: 'friendly', language: 'tr', message_goal: 'x' },
  offer: { status: 'none' }, questions, counts: null,
})
const pick = (options: Record<string, string>): Selection =>
  Object.fromEntries(Object.entries(options).map(([q, option]) => [q, { option }]))

describe('preselection', () => {
  test('only the recommended option is selected', () => {
    const c = clarification([question({ id: 'q1', recommended }), question({ id: 'q2' })])
    expect(initialSelection(c)).toEqual({ q1: { option: 'a' } })
  })
  test('a single option is not selected either', () => {
    expect(initialSelection(clarification([question({ id: 'unsupported', kind: 'unsupported', options: [{ id: 'continue' }] })]))).toEqual({})
  })
  test('the question about a changed audience never has one', () => {
    const c = clarification([question({ id: 'changed', code: 'conditions_changed', recommended })])
    expect(initialSelection(c)).toEqual({})
  })
  test('a recommendation for an option that does not exist selects nothing', () => {
    expect(initialSelection(clarification([question({ id: 'q1', recommended: { ...recommended, option: 'z' } })]))).toEqual({})
  })
})

describe('own text', () => {
  test('is possible if the server says so, and never for a criterion that is not supported', () => {
    const q = question({ id: 'q1' })
    expect([true, false].map((allowed) => ownTextAllowed(clarification([q], allowed), q))).toEqual([true, false])
    const unsupported = question({ id: 'unsupported', kind: 'unsupported' })
    expect(ownTextAllowed(clarification([unsupported]), unsupported)).toBe(false)
  })
  test('counts once it has text, and not above 500 characters', () => {
    const c = clarification([question({ id: 'q1' })])
    const open = (text: string) => openQuestions(c, { q1: { text } }).length
    expect([open(''), open('  \n'), open('x'), open('x'.repeat(500)), open('x'.repeat(501))]).toEqual([1, 1, 0, 0, 1])
  })
  test('is counted in code points after NFC, like in the backend', () => {
    const c = clarification([question({ id: 'q1' })])
    expect(openQuestions(c, { q1: { text: '👍'.repeat(500) } })).toEqual([])
    expect(openQuestions(c, { q1: { text: 's\u0327'.repeat(500) } })).toEqual([])
  })
})

describe('answers', () => {
  const c = clarification([question({ id: 'q1' }), question({ id: 'offer', kind: 'offer', options: [{ id: 'none' }] })])
  test('every question needs one', () => {
    expect(openQuestions(c, {}).map((q) => q.id)).toEqual(['q1', 'offer'])
    expect(openQuestions(c, pick({ q1: 'a' })).map((q) => q.id)).toEqual(['offer'])
    expect(firstOpen(c, pick({ q1: 'a', offer: 'none' }))).toBeUndefined()
  })
  test('an option of an earlier round does not answer a question with the same ID', () => {
    expect(openQuestions(c, pick({ q1: 'z', offer: 'none' })).map((q) => q.id)).toEqual(['q1'])
  })
  test('are sent as option or text, with the ID of the clarification', () => {
    expect(answersOf(c, { q1: { text: ' En az 2.000 TL ' }, offer: { option: 'none' } })).toEqual({
      clarification_id: 'c1',
      answers: [{ question: 'q1', text: ' En az 2.000 TL ' }, { question: 'offer', option: 'none' }],
    })
  })
})

test('a question is a confirmation if there is only one possible answer', () => {
  const all = question({ id: 'audience', code: 'no_conditions', options: [{ id: 'all', code: 'all_customers' }] })
  expect(isConfirmation(clarification([all]), all)).toBe(false) // or an own text
  expect(isConfirmation(clarification([all], false), all)).toBe(true)
  const unsupported = question({ id: 'unsupported', kind: 'unsupported', options: [{ id: 'continue' }] })
  expect(isConfirmation(clarification([unsupported]), unsupported)).toBe(true)
})

describe('counts', () => {
  const c = clarification([question({ id: 'q1' }), question({ id: 'q2' }), question({ id: 'offer', kind: 'offer' })])
  const row = (q1: string, q2: string, matched: number): CombinationCount => ({ choice: { q1, q2 }, matched, sms: matched - 1, email: matched - 2 })
  const rows = [row('a', 'a', 100), row('a', 'b', 80), row('b', 'a', 0)] // b,b is missing

  test('the row of the selected combination', () => {
    expect(countOf(c, rows, pick({ q1: 'a', q2: 'b' }))?.matched).toBe(80)
  })
  test('of another option, while the other answers stay', () => {
    expect(countOf(c, rows, pick({ q1: 'a', q2: 'a' }), { q1: 'b' })).toMatchObject({ matched: 0 })
  })
  test('an open question about the offer does not matter', () => {
    expect(countOf(c, rows, pick({ q1: 'a', q2: 'a', offer: 'a' }))?.matched).toBe(100)
    expect(countOf(c, rows, pick({ q1: 'a', q2: 'a' }))?.matched).toBe(100)
  })
  test('there is none while another audience question is open', () => {
    expect(countOf(c, rows, pick({ q1: 'a' }))).toBeNull()
    expect(countOf(c, rows, {}, { q1: 'a' })).toBeNull()
  })
  test('an open confirmation hides no number, but an own text in it does', () => {
    const confirm = question({ id: 'confirm', code: 'confirm_understanding', options: [{ id: 'yes', code: 'confirmed' }] })
    const asked = clarification([question({ id: 'q1' }), confirm])
    const counts = [{ choice: { q1: 'a', confirm: 'yes' }, matched: 7, sms: 6, email: 5 }]
    expect(countOf(asked, counts, pick({ q1: 'a' }))?.matched).toBe(7)
    expect(countOf(asked, counts, { q1: { option: 'a' }, confirm: { text: 'No' } })).toBeNull()
  })
  test('there is none with an own text', () => {
    expect(countOf(c, rows, { q1: { option: 'a' }, q2: { text: 'something' } })).toBeNull()
    expect(countOf(c, rows, { q1: { option: 'a' }, q2: { text: '' } }, { q1: 'b' })).toBeNull()
  })
  test('a missing combination is null and not 0', () => {
    expect(countOf(c, rows, pick({ q1: 'b', q2: 'b' }))).toBeNull()
  })
  test('no rows at all', () => {
    expect(countOf(c, [], pick({ q1: 'a', q2: 'a' }))).toBeNull()
  })
})

test('an own text is unsent unless the history contains it', () => {
  const typed = { id: 'c1', texts: ['En az 2.000 TL'] }
  const round = (id: string, text: string): Round => ({
    clarification: { ...clarification([]), id }, answered_at: '', submission: { clarification_id: id, answers: [{ question: 'q1', text }] },
  })
  expect(unsentTexts(typed, [])).toEqual(['En az 2.000 TL'])
  expect(unsentTexts(typed, [round('c1', 'En az 2.000 TL')])).toEqual([])
  expect(unsentTexts(typed, [round('c1', 'Answer of another tab')])).toEqual(['En az 2.000 TL'])
  expect(unsentTexts(typed, [round('c0', 'En az 2.000 TL')])).toEqual(['En az 2.000 TL'])
  expect(unsentTexts({ id: 'c1', texts: [' '] }, [])).toEqual([])
})
