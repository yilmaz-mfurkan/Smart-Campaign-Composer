import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { reviewCampaign } from '../dev/fixtures'
import { follow } from './live'
import type { Campaign } from './types'

class FakeSource {
  static all: FakeSource[] = []
  static get last() { return FakeSource.all.at(-1)! }
  closed = false
  onerror: (() => void) | null = null
  readonly url: string
  private listeners: Record<string, (e: { data: string }) => void> = {}
  constructor(url: string) { this.url = url; FakeSource.all.push(this) }
  addEventListener(name: string, listener: (e: { data: string }) => void) { this.listeners[name] = listener }
  send(name: string, data: unknown) { this.listeners[name]!({ data: typeof data === 'string' ? data : JSON.stringify(data) }) }
  close() { this.closed = true }
}
const review = reviewCampaign()
const completed: Campaign = { ...review, status: 'completed', version: 9 }

let answers: (Campaign | number)[] // the last one repeats. A number is a failed status, and 0 no answer
let requests: number
const on = { state: vi.fn(), delivery: vi.fn(), interrupted: vi.fn(), gone: vi.fn() }
const settle = () => vi.advanceTimersByTimeAsync(0)
beforeEach(() => {
  vi.useFakeTimers()
  FakeSource.all = []
  answers = [review]
  requests = 0
  vi.stubGlobal('EventSource', FakeSource)
  vi.stubGlobal('fetch', async () => {
    requests++
    const next = answers.length > 1 ? answers.shift()! : answers[0]!
    if (next === 0) throw new TypeError('no answer')
    return typeof next === 'number' ? new Response(JSON.stringify({ code: next === 404 ? 'not_found' : 'internal_error' }), { status: next }) : new Response(JSON.stringify(next))
  })
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

test('loads the campaign, then follows it', async () => {
  const live = follow('7', on)
  await settle()
  expect(on.state).toHaveBeenCalledWith(review)
  expect(FakeSource.last.url).toBe('/api/campaigns/7/events')
  FakeSource.last.send('state', { ...review, version: 6 })
  expect(on.state).toHaveBeenLastCalledWith({ ...review, version: 6 })
  const event = { version: 6, read_at: review.read_at, delivery: [] }
  FakeSource.last.send('delivery', event)
  expect(on.delivery).toHaveBeenCalledWith(event)
  live.stop()
  expect(FakeSource.last.closed).toBe(true)
})

test('an unknown campaign ends it, and no stream is opened', async () => {
  answers = [404]
  follow('7', on)
  await vi.advanceTimersByTimeAsync(60_000)
  expect(on.gone).toHaveBeenCalledTimes(1)
  expect([requests, FakeSource.all.length]).toEqual([1, 0])
})

test('a finished campaign needs no stream', async () => {
  answers = [completed]
  follow('7', on)
  await vi.advanceTimersByTimeAsync(60_000)
  expect([on.state.mock.calls.length, requests, FakeSource.all.length]).toEqual([1, 1, 0])
})
test('the stream is closed when the campaign finishes, or the browser would connect forever', async () => {
  follow('7', on)
  await settle()
  FakeSource.last.send('state', completed)
  expect(FakeSource.last.closed).toBe(true)
  FakeSource.last.onerror?.() // the server ends the stream at the same time
  await vi.advanceTimersByTimeAsync(60_000)
  expect([requests, FakeSource.all.length]).toEqual([1, 1])
})

test('a lost stream is opened again at once, without a message', async () => {
  follow('7', on)
  await settle()
  FakeSource.last.onerror!()
  expect(FakeSource.all[0]!.closed).toBe(true)
  await settle()
  expect(FakeSource.all).toHaveLength(2)
  FakeSource.last.send('state', review)
  expect(on.interrupted).not.toHaveBeenCalled()
})

test('without a server, the pauses grow up to 30 seconds and never end', async () => {
  follow('7', on)
  await settle()
  answers = [0]
  requests = 0
  FakeSource.last.onerror!()
  await settle()
  for (const seconds of [1, 2, 4, 8, 16, 30, 30, 30]) {
    const before = requests
    await vi.advanceTimersByTimeAsync(seconds * 1000 - 1)
    expect(requests).toBe(before)
    await vi.advanceTimersByTimeAsync(1)
    expect(requests).toBe(before + 1)
  }
  expect(on.interrupted.mock.calls[0]![0].problem.code).toBe('server_unreachable')
})

test('the message goes away when the stream works again, and not earlier', async () => {
  follow('7', on)
  await settle()
  answers = [500, 500, review]
  FakeSource.last.onerror!()
  await vi.advanceTimersByTimeAsync(3000)
  expect(on.interrupted).not.toHaveBeenCalledWith(null)
  expect(on.interrupted.mock.lastCall![0].problem.code).toBe('internal_error')
  FakeSource.last.send('state', review)
  expect(on.interrupted).toHaveBeenLastCalledWith(null)
})

test('a stream that breaks at once does not lead to requests without a pause', async () => {
  follow('7', on)
  await settle()
  for (let i = 0; i < 50; i++) {
    FakeSource.last.onerror?.()
    await vi.advanceTimersByTimeAsync(100)
  }
  expect(requests).toBeLessThan(6)
})
test('ten stable seconds reset the pauses', async () => {
  follow('7', on)
  await settle()
  for (let i = 0; i < 3; i++) {
    FakeSource.last.onerror!()
    await vi.advanceTimersByTimeAsync(5000)
  }
  FakeSource.last.send('state', review)
  await vi.advanceTimersByTimeAsync(10_000)
  const before = FakeSource.all.length
  FakeSource.last.onerror!()
  await settle()
  expect(FakeSource.all).toHaveLength(before + 1)
})

test('trying now does not wait for the pause, and leaves only one stream', async () => {
  const live = follow('7', on)
  await settle()
  answers = [0]
  FakeSource.last.onerror!()
  await vi.advanceTimersByTimeAsync(20_000)
  answers = [review]
  live.retry()
  await settle()
  expect(FakeSource.all.filter((s) => !s.closed)).toHaveLength(1)
  await vi.advanceTimersByTimeAsync(60_000)
  expect(FakeSource.all.filter((s) => !s.closed)).toHaveLength(1)
})

test('nothing arrives after it was stopped, also not a slow answer', async () => {
  const live = follow('7', on)
  live.stop()
  await vi.advanceTimersByTimeAsync(60_000)
  expect(on.state).not.toHaveBeenCalled()
  expect(FakeSource.all).toHaveLength(0)
})

test('an event that cannot be read leads to a new connection', async () => {
  follow('7', on)
  await settle()
  FakeSource.last.send('state', '{"half')
  await settle()
  expect(FakeSource.all).toHaveLength(2)
  expect(FakeSource.all[0]!.closed).toBe(true)
})
