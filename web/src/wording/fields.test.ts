import { expect, test } from 'vitest'
import { fieldText } from './fields'

test.each([
  ['purchased.within_days', { code: 'not_whole' }, 'Enter whole days, from 1 to 3,650.'],
  ['purchased.within_days', { code: 'out_of_range', meta: { min: 1, max: 3650 } }, 'Enter whole days, from 1 to 3,650.'],
  ['total_spent.min', { code: 'invalid_amount' }, 'Enter an amount such as 2,000, 2.000 or 2,000.50.'],
  ['total_spent.max', { code: 'out_of_range' }, 'Enter at most 10,000,000 TL.'],
  ['intent.offer.value', { code: 'out_of_range', meta: { min: 1, max: 100 } }, 'Enter a whole number from 1 to 100.'],
  ['city.in', { code: 'unknown_city', meta: { value: '<b>Paris' } }, '“<b>Paris” is not in the list of provinces.'],
  ['conditions', { code: 'empty_rule' }, 'Add at least one condition.'],
  ['intent.message_goal', { code: 'percentage_not_allowed' }, 'Enter percentages in the offer field, not here.'],
])('%s %o', (key, problem, text) => expect(fieldText(key, problem)).toBe(text))

test('an unknown code gets a general text', () => {
  expect(fieldText('city.in', { code: 'brand_new' })).toBe('This value can’t be used.')
})
