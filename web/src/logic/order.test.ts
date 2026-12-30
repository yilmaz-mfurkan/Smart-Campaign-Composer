import { expect, test } from 'vitest'
import { isNewer } from './order'

const at = (version: number, read_at: string) => ({ version, read_at })

test('the higher version is newer, also if it was read earlier', () => {
  expect(isNewer(at(4, '2026-12-31T14:00:00Z'), at(3, '2026-12-31T14:05:00Z'))).toBe(true)
  expect(isNewer(at(3, '2026-12-31T14:05:00Z'), at(4, '2026-12-31T14:00:00Z'))).toBe(false)
})

test('with the same version, the later read is newer', () => {
  expect(isNewer(at(3, '2026-12-31T14:00:01Z'), at(3, '2026-12-31T14:00:00Z'))).toBe(true)
  // The state after the count expired, and then a slow GET from before it.
  expect(isNewer(at(3, '2026-12-31T14:14:59Z'), at(3, '2026-12-31T14:15:00Z'))).toBe(false)
})

test('the same state is not newer', () => {
  expect(isNewer(at(3, '2026-12-31T14:00:00Z'), at(3, '2026-12-31T14:00:00Z'))).toBe(false)
})

test('microseconds count, because Postgres has them and Date does not', () => {
  expect(isNewer(at(3, '2026-12-31T14:00:00.000002Z'), at(3, '2026-12-31T14:00:00.000001Z'))).toBe(true)
  expect(isNewer(at(3, '2026-12-31T14:00:00.000001Z'), at(3, '2026-12-31T14:00:00.000002Z'))).toBe(false)
  // Go leaves out zeros at the end.
  expect(isNewer(at(3, '2026-12-31T14:00:00.1Z'), at(3, '2026-12-31T14:00:00.09Z'))).toBe(true)
  expect(isNewer(at(3, '2026-12-31T14:00:00.1Z'), at(3, '2026-12-31T14:00:00Z'))).toBe(true)
})

test('an offset does not change the order', () => {
  expect(isNewer(at(3, '2026-12-31T17:00:00+03:00'), at(3, '2026-12-31T14:30:00Z'))).toBe(false)
})
