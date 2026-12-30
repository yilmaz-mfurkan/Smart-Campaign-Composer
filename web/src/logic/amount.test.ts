import { expect, test } from 'vitest'
import { parseAmount } from './amount'

test.each([
  ['2000', 2000], ['2.000', 2000], ['2,000', 2000], ['2.000.000', 2000000], ['2,000,000', 2000000],
  ['2000,50', 2000.5], ['2000.5', 2000.5], ['2.000,50', 2000.5], ['2,000.50', 2000.5], ['0', 0], ['0,75', 0.75],
  [' 2.000 TL ', 2000], ['2000tl', 2000],
])('%s is %d', (text, value) => expect(parseAmount(text)).toBe(value))

test('three digits after a separator are thousands, never decimals', () => {
  expect(parseAmount('1.500')).toBe(1500)
})
test.each(['20 00', '2 000', '1.0000', '1.00,000', '1.000.50', '02.000', '2000.000', '0.500', '1,00,0', '-5', '1e3', '2.000.', 'TL', 'abc', '٢٠٠', '1.000,000'])(
  '%s is an error and is never joined to another number', (text) => expect(parseAmount(text)).toBe('malformed'),
)
test.each(['', '   '])('an empty field is no amount and not 0', (text) => expect(parseAmount(text)).toBe('empty'))
