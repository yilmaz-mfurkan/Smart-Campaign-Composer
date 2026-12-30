import { expect, test } from 'vitest'
import type { Assumption, Condition } from '../api/types'
import { assumptionText, conditionsText, ruleText, sideText } from './rule'

const plain = (parts: { text: string }[]) => parts.map((p) => p.text).join('')
const city: Condition = { type: 'city', in: ['Ankara', 'İzmir'] }

test('a rule is a sentence in a fixed order', () => {
  expect(plain(conditionsText([{ type: 'purchased', within_days: 60 }, city]))).toBe('Ankara or İzmir · Purchased in the last 60 days')
  expect(plain(conditionsText([{ type: 'abandoned_cart', within_days: 1 }]))).toBe('Added to cart in the last 1 day, no purchase since')
})

test('amounts have separators, and decimals only if there are some', () => {
  const spent = (min?: number, max?: number) => plain(conditionsText([{ type: 'total_spent', min, max }]))
  expect(spent(1000)).toBe('Spent at least 1,000 TL')
  expect(spent(undefined, 2000.5)).toBe('Spent at most 2,000.50 TL')
  expect(spent(0, 500)).toBe('Spent 0 to 500 TL')
})

test('an unknown condition stays visible', () => {
  expect(plain(conditionsText([{ type: 'loyalty_level' } as unknown as Condition]))).toBe('Another condition (loyalty_level)')
})

test('only the scope means all customers', () => {
  expect(plain(ruleText({ scope: 'ALL_CUSTOMERS' }))).toBe('All customers, without conditions')
  expect(plain(ruleText({ scope: 'SEGMENT', conditions: [] }))).toBe('No conditions')
  expect(plain(ruleText({ scope: 'SEGMENT' }))).toBe('No conditions')
})

test('a side of a changed audience without conditions is not all customers', () => {
  expect(plain(sideText([], [city]))).toBe('Without Ankara or İzmir')
  expect(plain(sideText(undefined, [city]))).toBe('Without Ankara or İzmir')
  expect(plain(sideText([], undefined))).toBe('Without this condition')
  expect(plain(sideText([city], []))).toBe('Ankara or İzmir')
})

test('assumptions, with a general text for unknown fields', () => {
  expect(assumptionText({ condition: 'purchased', field: 'within_days', value: 30 })).toBe('the last 30 days')
  expect(assumptionText({ condition: 'city', field: 'in', value: 'Van' })).toBe('Van')
  expect(assumptionText({ condition: 'total_spent', field: 'min', value: '2000.5' })).toBe('at least 2,000.50 TL')
  expect(assumptionText({ condition: 'x', field: 'y', value: 7 } as unknown as Assumption)).toBe('7')
})
