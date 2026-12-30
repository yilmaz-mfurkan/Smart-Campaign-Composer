// Renders the screens to HTML, which needs no browser and no extra package.
import { createSSRApp, h, ref, type VNode } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { expect, test, vi } from 'vitest'
import type { Campaign } from '../api/types'
import { RAIL } from '../components/shell'
import { reviewCampaign, states } from '../dev/fixtures'
import AnalysisScreen from './AnalysisScreen.vue'
import CampaignView from './CampaignView.vue'
import DeliveryScreen from './DeliveryScreen.vue'
import QuestionsScreen from './QuestionsScreen.vue'
import ReviewScreen from './ReviewScreen.vue'

const act = async () => {}
async function render(campaign: Campaign): Promise<string> {
  const { status, clarification } = campaign
  const view =
    status === 'needs_input' && clarification ? h(QuestionsScreen, { campaign, clarification, act })
    : status === 'review' ? h(ReviewScreen, { campaign, act })
    : status === 'sending' || status === 'completed' ? h(DeliveryScreen, { campaign })
    : h(AnalysisScreen, { campaign, act })
  return toHtml(view)
}
function toHtml(view: VNode): Promise<string> {
  // The shell provides this in the application.
  const app = createSSRApp({ render: () => view }).provide(RAIL, { collapsed: ref(false), open: () => {} })
  // Vue separates neighbouring texts with comments.
  return renderToString(app).then((html) => html.replace(/<!--.*?-->/g, ''))
}
const state = (name: string) => structuredClone(states[name]!.campaign!)
const inputs = (html: string) => html.match(/<input[^>]*type="(?:radio|checkbox)"[^>]*>/g) ?? []
const checked = (html: string) => inputs(html).filter((i) => / checked/.test(i))

test.each(Object.entries(states).filter(([, s]) => s.campaign))('%s renders without a warning', async (_, s) => {
  const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
  const html = await render(s.campaign!)
  expect(html).toContain('<h1')
  expect(html).not.toMatch(/undefined|NaN|\[object/)
  expect(warn).not.toHaveBeenCalled()
  warn.mockRestore()
})

test('only the recommended option is preselected', async () => {
  const html = await render(state('questions'))
  expect(checked(html)).toHaveLength(1)
  expect(checked(html)[0]).toContain('name="q1"')
})
test.each(['question-changed', 'question-changed-all', 'question-offer', 'question-nobody', 'question-confirm', 'question-unknown'])(
  '%s starts without a selection', async (name) => {
    const html = await render(state(name))
    expect(inputs(html).length).toBeGreaterThan(0)
    expect(checked(html)).toHaveLength(0)
  },
)
test('the changed question ignores a recommendation', async () => {
  const campaign = state('question-changed')
  campaign.clarification!.questions[0]!.recommended = { option: 'new', reason: 'Because', quote: '' }
  const html = await render(campaign)
  expect(checked(html)).toHaveLength(0)
  expect(html).not.toContain('Recommended')
})
test('own text is offered in the second round and not in the third', async () => {
  expect(await render(state('question-changed'))).toContain('Something else')
  expect(await render(state('question-last'))).not.toContain('Something else')
})
test('a side without a condition is never called all customers', async () => {
  const html = await render(state('question-last'))
  expect(html.toLowerCase()).not.toContain('all customers')
})
test('a missing count shows no number, and a count of 0 stays a 0', async () => {
  const missing = await render(state('question-missing-count'))
  expect(missing.match(/class="count"/g)).toHaveLength(1)
  const campaign = state('question-missing-count')
  campaign.clarification!.counts!.combinations.push({ choice: { q2: 'b' }, matched: 0, sms: 0, email: 0 })
  expect((await render(campaign)).match(/class="count"/g)).toHaveLength(2)
})

test('text is never rendered as HTML', async () => {
  const html = await render(state('review-html'))
  expect(html).not.toMatch(/<script|<img|<i>x|<a href="#">link/)
  expect(html).toContain('&lt;script&gt;')
})
test('an unknown blocker gets a general text and holds the approval', async () => {
  const html = await render(reviewCampaign({ blockers: [{ code: 'brand_new_problem', field: 'nowhere' }] }))
  expect(html).toContain('1 issue to fix')
  expect(html).toContain('id="page-notices"')
})
test('approval is available without blockers and warnings to accept', async () => {
  const button = (html: string) => html.match(/<button[^>]*>(?:(?!<\/button>).)*Approve and send/s)?.[0].split('<button').pop()
  expect(button(await render(reviewCampaign()))).not.toContain('aria-disabled="true"')
  expect(button(await render(state('review-large')))).toContain('aria-disabled="true"')
})
test('not confirmed has its own number and is not called failed', async () => {
  const campaign = state('finished')
  campaign.delivery = [{ channel: 'sms', paused_until: null, counts: { sent: 10, unknown: 4, failed: 0, skipped: 0, sending: 0, pending: 0 } }]
  const html = await render(campaign)
  const number = (name: string) => html.match(new RegExp(`${name}</dt><dd[^>]*>(\\d+)`))?.[1]
  expect(number('Not confirmed')).toBe('4')
  expect(number('Failed')).toBe('0')
  expect(html).toContain('may have been accepted')
})

test.each(['review-nobody', 'review-one-channel', 'review-large'])('%s leads to the audience editor from its notice', async (name) => {
  const html = await render(state(name))
  expect(html.match(/Edit audience/g)!.length).toBeGreaterThan(1) // in the summary and in the notice
})
test('a failed analysis can be continued by hand', async () => {
  expect(await render(state('analysis-failed'))).toContain('Set up manually')
})
test.each(['questions', 'question-last', 'question-offer'])('%s offers to set the audience', async (name) => {
  expect(await render(state(name))).toContain('Set the audience myself')
})

test('a campaign set up by hand has no answers and no text', async () => {
  const html = await render(state('review-manual'))
  expect(html).toContain('Where does this offer come from?')
  expect(html).not.toContain('Please check')
})

test('without live updates, the last state stays and the page says how old it is', async () => {
  vi.stubGlobal('document', { title: '' })
  vi.stubGlobal('window', { scrollTo: () => {} })
  const page = (interrupted: boolean) => toHtml(h(CampaignView, { campaign: state('sending-interrupted'), act, interrupted }))
  const html = await page(true)
  expect(html).toContain('Live updates are interrupted')
  expect(html).toContain('Sending continues.')
  expect(html).toContain('of 168')
  expect(await page(false)).not.toContain('interrupted')
  vi.unstubAllGlobals()
})
test('counting again shows the difference, and nothing without one', async () => {
  expect(await render(state('review-counted'))).toContain('12 added, 8 removed')
  expect(await render(state('review'))).not.toMatch(/added,|No change/)
})

test('an outdated text can be kept, and only that one', async () => {
  const html = await render(state('review-many'))
  expect(html.match(/Keep text/g)).toHaveLength(1)
  expect(html).toContain('The tone changed after this email was written.')
  expect(await render(state('review'))).not.toContain('Keep text')
})
