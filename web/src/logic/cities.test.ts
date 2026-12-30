import { expect, test } from 'vitest'
import { findProvince, PROVINCES } from './cities'

test('there are 81 provinces', () => expect(new Set(PROVINCES).size).toBe(81))
test.each([
  ['istanbul', 'İstanbul'], ['ISTANBUL', 'İstanbul'], ['ıstanbul', 'İstanbul'], ['İSTANBUL', 'İstanbul'], ['Istanbul ', 'İstanbul'],
  ['izmir', 'İzmir'], ['canakkale', 'Çanakkale'], ['Igdir', 'Iğdır'], ['sanliurfa', 'Şanlıurfa'],
])('%s is found', (typed, city) => expect(findProvince(typed)).toBe(city))
test.each(['Paris', 'Ank', ''])('"%s" is not a province', (typed) => expect(findProvince(typed)).toBeUndefined())
