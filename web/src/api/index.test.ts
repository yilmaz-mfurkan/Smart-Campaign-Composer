import { afterEach, expect, test, vi } from 'vitest'
import { reviewCampaign } from '../dev/fixtures'
import { approvalRequest } from '../logic/approval'
import { getCampaign, send } from '.'
import { ApiError } from './error'
import type { Action } from './types'

afterEach(() => vi.unstubAllGlobals())
function answer(status: number, body: unknown) {
  const fetch = vi.fn(async (_url: string, _init: RequestInit) => new Response(typeof body === 'string' ? body : JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', fetch)
  return fetch
}
const campaign = reviewCampaign()
const { rule, intent } = campaign
const submission = { clarification_id: 'c1', answers: [{ question: 'q1', option: 'a' }] }

test.each<[Action, string, string, unknown]>([
  [{ type: 'analyze', version: 3 }, 'POST', '/analyze', { version: 3 }],
  [{ type: 'answer', version: 3, submission }, 'POST', '/answers', { version: 3, ...submission }],
  [{ type: 'edit', version: 3, rule: rule! }, 'PATCH', '', { version: 3, rule }],
  [{ type: 'edit', version: 3, rule: rule!, intent: intent! }, 'PATCH', '', { version: 3, rule, intent }],
  [{ type: 'save_message', version: 3, channel: 'sms', message: { body: 'x' } }, 'PATCH', '', { version: 3, channel: 'sms', message: { body: 'x' } }],
  [{ type: 'select_channels', version: 3, channels: [] }, 'PATCH', '', { version: 3, channels: [] }],
  [{ type: 'write', version: 3, channel: 'email', shorten: true }, 'POST', '/content/email', { version: 3, shorten: true }],
  [{ type: 'keep', version: 3, channel: 'email' }, 'POST', '/content/email/keep', { version: 3 }],
  [{ type: 'count_again', version: 3 }, 'POST', '/snapshot', { version: 3 }],
  [{ type: 'approve', request: approvalRequest(campaign, []) }, 'POST', '/approve', approvalRequest(campaign, [])],
])('%o', async (action, method, path, body) => {
  const fetch = answer(200, campaign)
  expect(await send('id 1', action)).toEqual(campaign)
  const [url, init] = fetch.mock.calls[0]!
  expect([url, init.method]).toEqual([`/api/campaigns/id%201${path}`, method])
  expect(JSON.parse(init.body as string)).toEqual(body)
})

const failure = (promise: Promise<unknown>) => promise.then(() => { throw new Error('no error') }, (e: ApiError) => e)

test('a conflict brings the current campaign', async () => {
  answer(409, { code: 'version_conflict', campaign })
  const e = await failure(send('1', { type: 'count_again', version: 1 }))
  expect(e).toMatchObject({ status: 409, problem: { code: 'version_conflict' }, campaign })
})
test('an invalid edit brings every problem with its field', async () => {
  const problems = [{ code: 'empty_rule', field: 'conditions' }, { code: 'out_of_range', field: 'intent.offer.value' }]
  answer(422, { code: 'invalid_input', problems })
  expect((await failure(send('1', { type: 'edit', version: 1 }))).problems).toEqual(problems)
})
test('the message of an error has no values, because errors reach the console', async () => {
  answer(422, { code: 'invalid_input', meta: { value: 'secret' }, problems: [{ code: 'unknown_city', meta: { value: 'secret' } }] })
  expect(String(await failure(send('1', { type: 'edit', version: 1 })))).not.toContain('secret')
})
test('an error page of the proxy is not mistaken for an answer', async () => {
  answer(502, '<html>Bad gateway</html>')
  expect((await failure(getCampaign('1'))).problem.code).toBe('server_unreachable')
  answer(200, '<html></html>')
  expect((await failure(getCampaign('1'))).problem.code).toBe('unexpected_response')
})
test('without an answer nobody knows the result', async () => {
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('failed')))
  expect(await failure(send('1', { type: 'count_again', version: 1 }))).toMatchObject({ status: 0, problem: { code: 'server_unreachable' } })
})
