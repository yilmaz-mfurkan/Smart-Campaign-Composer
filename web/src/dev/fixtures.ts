// Invented data for the development page and the tests. Nothing here is part of the
// production build, and no screen reads it.
import type {
  Action, Campaign, CampaignListItem, ChannelDelivery, ChannelState, Clarification, Condition, Config, Intent, Message, Preview, Problem, Question,
} from '../api/types'

export const config: Config = {
  llm: 'mock',
  demo_tools: true,
  examples: [
    { title: 'New coffee collection', brief: 'Announce our new coffee collection to customers in Ankara and İzmir who bought from us recently. Offer 15% off this week. Write a warm, friendly SMS and email in Turkish.' },
    { title: 'Weekend tasting', brief: 'Ankara ve İzmir’de son 60 günde alışveriş yapan müşterilerimizi hafta sonu kahve tadımına davet et. Bu hafta %15 indirim sun. Türkçe, samimi bir SMS ve e-posta yaz.' },
    { title: 'Winter brew guide', brief: 'Email customers in Ankara and İzmir who purchased in the past 60 days. Share our winter brewing guide and offer 15% off this week. Write in Turkish with a friendly tone.' },
    { title: 'Abandoned cart reminder', brief: "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun." },
  ],
}

const BRIEF = 'Sepetine ürün ekleyip alışveriş yapmayan, çok harcayan İstanbul’daki kadın müşterilere %30 indirimi hatırlat. Samimi bir SMS ve e-posta yaz.'
const GOAL = 'Sepette kalan ürünleri hatırlat'

/** Today at this time, so that the pages show a time without a day. */
const today = (hours: number, minutes: number) => {
  const date = new Date()
  date.setHours(hours, minutes, 0, 0)
  return date.toISOString()
}

const city: Condition = { type: 'city', in: ['İstanbul'] }
const cart = (days: number): Condition => ({ type: 'abandoned_cart', within_days: days })
const spent = (min: number): Condition => ({ type: 'total_spent', min })
const intent: Intent = { offer: { type: 'percent', value: 30 }, tone: 'friendly', language: 'tr', message_goal: GOAL }

/* --- texts --- */
export const SMS = 'Merhaba {{first_name}}, sepetindeki ürünler hâlâ seni bekliyor. %30 indirimle alışverişini şimdi tamamlayabilirsin.'
const LONG_SMS = 'Merhaba {{first_name}}, sepetindeki ürünler hâlâ seni bekliyor. Sana özel %30 indirimle alışverişini hemen şimdi tamamlayabilirsin. Kaçırma, stoklar azalıyor!'
const EMAIL: Message = {
  subject: '{{first_name}}, sepetindekileri unutma',
  body: 'Merhaba {{first_name}},\n\nSepetine eklediğin ürünler hâlâ seni bekliyor.\n\nAlışverişini şimdi tamamlarsan %30 indirim senin. Sepetine dönmen yeterli.\n\nSevgiler',
}
const PEOPLE = [
  { first_name: 'Ayşe', last_name: 'Yılmaz', city: 'İstanbul' },
  { first_name: 'Can', last_name: 'Ak', city: 'Van' },
  { first_name: 'Muhammed Selahaddin', last_name: 'Karamanoğlu', city: 'Afyonkarahisar' },
]
/** The server renders previews. This only imitates it for the sample texts. */
const previews = (m: Message): Preview[] =>
  PEOPLE.map((customer) => {
    const fill = (text: string) => text.replace(/\{\{(first_name|last_name|city)\}\}/g, (_, k: keyof typeof customer) => customer[k])
    return { customer, message: { ...(m.subject !== undefined && { subject: fill(m.subject) }), body: fill(m.body) } }
  })

const channel = (name: 'sms' | 'email', message: Message | null, recipients: number, more: Partial<ChannelState> = {}): ChannelState => ({
  channel: name, selected: true, status: message ? 'ready' : 'empty', recipients, message, error: null, stale: null,
  previews: message ? previews(message) : [], draft: null, ...more,
})

/* --- questions --- */
const PERIOD: Question = {
  id: 'q1', kind: 'audience', text: 'Which customers did not buy?', quote: 'sepetine ürün ekleyip alışveriş yapmayan',
  options: [
    { id: 'a', label: 'No purchase after adding to the cart', detail: 'They may have bought something earlier.', conditions: [cart(30)], assumptions: [{ condition: 'abandoned_cart', field: 'within_days', value: 30 }] },
    { id: 'b', label: 'No purchase at all in this period', detail: 'Leaves out everyone who bought anything.', conditions: [{ type: 'added_to_cart', within_days: 30 }, { type: 'not_purchased', within_days: 30 }], assumptions: [{ condition: 'not_purchased', field: 'within_days', value: 30 }] },
  ],
  recommended: { option: 'a', reason: 'The brief is about products left in the cart.', quote: 'sepetine ürün ekleyip' },
}
const SPENDING: Question = {
  id: 'q2', kind: 'audience', text: 'What does spending a lot mean?', quote: 'çok harcayan', recommended: null,
  options: [{ id: 'a', label: 'At least 1,000 TL in total', conditions: [spent(1000)] }, { id: 'b', label: 'At least 3,000 TL in total', conditions: [spent(3000)] }],
}
const UNSUPPORTED: Question = {
  id: 'unsupported', kind: 'unsupported', code: 'criteria_not_supported', criteria: ['kadın müşterilere'], recommended: null,
  options: [{ id: 'continue', code: 'continue_without' }],
}
const OFFER: Question = {
  id: 'offer', kind: 'offer', code: 'offer_unclear', quote: '%50’ye varan indirim', recommended: null,
  options: [{ id: 'flat_50', code: 'flat_discount', percent: 50 }, { id: 'none', code: 'no_offer_in_text' }],
}
const NOBODY: Question = { id: 'audience', kind: 'audience', code: 'no_conditions', recommended: null, options: [{ id: 'all', code: 'all_customers' }] }
const CONFIRM: Question = { id: 'confirm', kind: 'audience', code: 'confirm_understanding', recommended: null, options: [{ id: 'yes', code: 'confirmed' }] }
/** Codes that are newer than this frontend. */
const NEWER = { id: 'x', kind: 'new_kind', code: 'new_code', recommended: null, options: [{ id: 'one', code: 'new_option' }, { id: 'two', conditions: [{ type: 'loyalty_level' }] }] } as unknown as Question
const changed = (earlier: Question['options'][number], later: Question['options'][number]): Question => ({
  id: 'changed', kind: 'audience', code: 'conditions_changed', recommended: null, options: [earlier, later],
})

const clarification = (questions: Question[], more: Partial<Clarification> = {}): Clarification => ({
  id: '0197f0c2-0000-7000-8000-000000000001', round: 1, own_text_allowed: true, conditions: [city], assumptions: [], channels: ['sms', 'email'], intent,
  offer: { status: 'clear', quote: '%30 indirim', source: 'brief' }, questions, counts: null, ...more,
})

/* --- campaigns --- */
const ID = '0197f0c2-0000-7000-8000-00000000000a'
function campaign(more: Partial<Campaign>): Campaign {
  return {
    id: ID, version: 3, read_at: today(14, 6), status: 'analyzing', title: BRIEF, brief: BRIEF, created_at: today(14, 0),
    approved_at: null, error: null, clarification: null, history: [], rule: null, intent: null,
    offer_evidence: null, assumptions: [], unsupported: [], snapshot: null, channels: [], blockers: [], warnings: [], lengths: [],
    delivery: [], ...more,
  }
}

type Row = [choice: Record<string, string>, matched: number, sms: number, email: number]
const asking = (c: Clarification, rows: Row[], more: Partial<Campaign> = {}) =>
  campaign({
    status: 'needs_input', title: GOAL, ...more,
    clarification: {
      ...c,
      counts: { reference_time: today(14, 2), customers: 5000, combinations: rows.map(([choice, matched, sms, email]) => ({ choice, matched, sms, email })) },
    },
  })

export function reviewCampaign(more: Partial<Campaign> = {}): Campaign {
  return campaign({
    status: 'review', title: GOAL, version: 5,
    history: [{
      clarification: clarification([PERIOD, SPENDING, UNSUPPORTED]), answered_at: today(14, 3),
      submission: { clarification_id: '0197f0c2-0000-7000-8000-000000000001', answers: [{ question: 'q1', option: 'a' }, { question: 'q2', option: 'a' }, { question: 'unsupported', option: 'continue' }] },
    }],
    rule: { scope: 'SEGMENT', conditions: [cart(30), city, spent(1000)] }, intent,
    offer_evidence: { quote: '%30 indirim', source: 'brief' },
    assumptions: [{ condition: 'abandoned_cart', field: 'within_days', value: 30 }], unsupported: ['kadın müşterilere'],
    snapshot: { id: 41, matched: 214, customers: 5000, sms: 168, email: 181, counted_at: today(14, 2), expires_at: today(14, 17), change: null },
    channels: [channel('sms', { body: SMS }, 168), channel('email', EMAIL, 181)],
    lengths: [
      { field: 'sms.body', limit: 160, longest: 134, too_long: 0, empty: 0 },
      { field: 'email.subject', limit: 80, longest: 56, too_long: 0, empty: 0 },
      { field: 'email.body', limit: 3000, longest: 210, too_long: 0, empty: 0 },
    ],
    ...more,
  })
}

const largeAudience = { code: 'large_audience', field: 'audience', requires_acknowledgement: true, meta: { share: 0.62, threshold: 0.5 } }
const everyone = {
  rule: { scope: 'ALL_CUSTOMERS' as const }, assumptions: [],
  snapshot: { id: 44, matched: 5000, customers: 5000, sms: 3925, email: 4230, counted_at: today(14, 2), expires_at: today(14, 17), change: null },
  channels: [channel('sms', { body: SMS }, 3925), channel('email', EMAIL, 4230)],
}

const counts = (sent: number, unknown: number, failed: number, skipped: number, sending: number, pending: number): ChannelDelivery['counts'] =>
  ({ sent, unknown, failed, skipped, sending, pending })
const inMinutes = (n: number) => new Date(Date.now() + n * 60_000).toISOString()
const sent = (status: 'sending' | 'completed', delivery: ChannelDelivery[], more: Partial<Campaign> = {}) =>
  reviewCampaign({ status, version: 6, approved_at: today(14, 8), delivery, ...more })

export interface DevState {
  group: string
  /** No live updates at the moment. */
  interrupted?: boolean
  name: string
  campaign?: Campaign
}

const INTERRUPTED = { code: 'interrupted' }
const LONG_GOAL = 'Sepetine ürün ekleyip alışverişini tamamlamayan müşterilere sepetlerini, ücretsiz kargo seçeneğini ve hafta sonuna kadar geçerli indirimi samimi bir dille, onları sıkmadan ve kısaca hatırlat'

/** Every state of the development page, by its address. */
export const states: Record<string, DevState> = {
  brief: { group: 'Brief', name: 'New campaign' },
  'brief-no-examples': { group: 'Brief', name: 'Examples not loaded' },
  analyzing: { group: 'Analysis', name: 'Waiting', campaign: campaign({}) },
  'analysis-failed': { group: 'Analysis', name: 'Failed', campaign: campaign({ status: 'analysis_failed', error: { code: 'timeout' } }) },

  questions: {
    group: 'Questions', name: 'Several, with a recommendation',
    campaign: asking(clarification([PERIOD, SPENDING, UNSUPPORTED]), [
      [{ q1: 'a', q2: 'a' }, 214, 168, 181], [{ q1: 'a', q2: 'b' }, 96, 71, 80], [{ q1: 'b', q2: 'a' }, 153, 119, 130], [{ q1: 'b', q2: 'b' }, 0, 0, 0],
    ]),
  },
  'question-single': { group: 'Questions', name: 'One question', campaign: asking(clarification([{ ...PERIOD }]), [[{ q1: 'a' }, 312, 241, 262], [{ q1: 'b' }, 227, 176, 191]]) },
  'question-missing-count': { group: 'Questions', name: 'A combination without a count', campaign: asking(clarification([SPENDING]), [[{ q2: 'a' }, 312, 241, 262]]) },
  'question-nobody': { group: 'Questions', name: 'No audience found', campaign: asking(clarification([NOBODY], { conditions: [] }), [[{ audience: 'all' }, 5000, 3925, 4230]]) },
  'question-offer': { group: 'Questions', name: 'Unclear offer', campaign: asking(clarification([OFFER], { offer: { status: 'unclear', quote: '%50’ye varan indirim', values: [50] } }), []) },
  'question-confirm': {
    group: 'Questions', name: 'Demo AI asks for confirmation',
    campaign: asking(clarification([CONFIRM], { conditions: [city, cart(30)], assumptions: [{ condition: 'abandoned_cart', field: 'within_days', value: 30 }] }), [[{ confirm: 'yes' }, 312, 241, 262]]),
  },
  'question-changed': {
    group: 'Questions', name: 'Audience changed',
    campaign: asking(clarification([changed({ id: 'earlier', code: 'keep_earlier', conditions: [cart(30)] }, { id: 'new', code: 'use_new', conditions: [cart(90)] })], { round: 2 }), [
      [{ changed: 'earlier' }, 127, 99, 107], [{ changed: 'new' }, 202, 158, 171],
    ]),
  },
  'question-changed-all': {
    group: 'Questions', name: 'Audience changed: all customers',
    campaign: asking(clarification([changed({ id: 'all', code: 'all_customers' }, { id: 'new', code: 'use_new', conditions: [{ type: 'city', in: ['Ankara'] }] })], { round: 2, conditions: [] }), [
      [{ changed: 'all' }, 5000, 3925, 4230], [{ changed: 'new' }, 640, 502, 541],
    ]),
  },
  'question-last': {
    group: 'Questions', name: 'Third round, one side without a condition',
    campaign: asking(
      clarification([changed({ id: 'earlier', code: 'keep_earlier', conditions: [city] }, { id: 'new', code: 'use_new', conditions: [] }), UNSUPPORTED], { round: 3, own_text_allowed: false, conditions: [cart(30)], assumptions: [{ condition: 'abandoned_cart', field: 'within_days', value: 30 }] }),
      [[{ changed: 'earlier' }, 312, 241, 262], [{ changed: 'new' }, 1560, 1225, 1320]],
    ),
  },
  'question-unknown': {
    group: 'Questions', name: 'Unknown codes',
    campaign: asking(clarification([NEWER]), []),
  },

  review: { group: 'Review', name: 'Ready', campaign: reviewCampaign() },
  'review-problems': {
    group: 'Review', name: 'Text too long, wrong percentage',
    campaign: reviewCampaign({
      channels: [channel('sms', { body: LONG_SMS }, 168), channel('email', { ...EMAIL, body: EMAIL.body.replace('%30', '%20') }, 181)],
      blockers: [{ code: 'content_too_long', field: 'sms.body', meta: { limit: 160, longest: 176, over_by: 16, affected_recipients: 3 } }],
      warnings: [{ code: 'offer_mismatch', field: 'email.body', requires_acknowledgement: false, meta: { offer: 30 } }],
      lengths: [{ field: 'sms.body', limit: 160, longest: 176, too_long: 3, empty: 0 }, { field: 'email.subject', limit: 80, longest: 56, too_long: 0, empty: 0 }],
    }),
  },
  'review-many': {
    group: 'Review', name: 'Several problems in one channel',
    campaign: reviewCampaign({
      channels: [channel('sms', { body: SMS }, 168), channel('email', EMAIL, 181, { stale: { changed: ['tone'], rule: reviewCampaign().rule!, intent: { ...intent, tone: 'formal' } } })],
      blockers: [
        { code: 'content_stale', field: 'email' }, { code: 'content_too_long', field: 'email.subject', meta: { limit: 80, longest: 81, over_by: 1, affected_recipients: 2 } },
        { code: 'unknown_variable', field: 'email.body', meta: { values: ['{firstname}'] } }, { code: 'brand_new_problem', field: 'sms.body' },
      ],
    }),
  },
  'review-writing': {
    group: 'Review', name: 'Texts are being written',
    campaign: reviewCampaign({
      channels: [channel('sms', null, 168, { status: 'generating' }), channel('email', EMAIL, 181, { status: 'generating' })], lengths: [],
      blockers: [{ code: 'generation_in_progress', field: 'sms' }, { code: 'generation_in_progress', field: 'email' }],
    }),
  },
  'review-no-text': {
    group: 'Review', name: 'Interrupted and failed',
    campaign: reviewCampaign({
      channels: [channel('sms', null, 168, { status: 'incomplete', error: INTERRUPTED }), channel('email', null, 181, { status: 'failed', error: { code: 'timeout' } })], lengths: [],
      blockers: [{ code: 'content_missing', field: 'sms.body' }, { code: 'content_missing', field: 'email.subject' }, { code: 'content_missing', field: 'email.body' }],
    }),
  },
  'review-empty': {
    group: 'Review', name: 'No text yet, and an error with earlier text',
    campaign: reviewCampaign({
      channels: [channel('sms', { body: SMS }, 168, { error: { code: 'timeout' } }), channel('email', null, 181)],
      blockers: [{ code: 'content_missing', field: 'email.subject' }, { code: 'content_missing', field: 'email.body' }],
    }),
  },
  'review-manual': {
    group: 'Review', name: 'Set up by hand, no text yet',
    campaign: reviewCampaign({
      history: [], assumptions: [], unsupported: [], offer_evidence: null, lengths: [],
      channels: [channel('sms', null, 168), channel('email', null, 181)],
      blockers: ['sms.body', 'email.subject', 'email.body'].map((field) => ({ code: 'content_missing', field })),
    }),
  },
  'review-large': { group: 'Review', name: 'Large audience', campaign: reviewCampaign({ ...everyone, warnings: [{ ...largeAudience, meta: { share: 1, threshold: 0.5 } }] }) },
  'review-one-channel': {
    group: 'Review', name: 'SMS off, email without recipients',
    campaign: reviewCampaign({
      channels: [channel('sms', { body: SMS }, 168, { selected: false }), channel('email', EMAIL, 0)], lengths: [],
      blockers: [{ code: 'no_eligible_recipients', field: 'audience' }],
    }),
  },
  'review-silent-channel': {
    group: 'Review', name: 'One channel without recipients',
    campaign: reviewCampaign({ channels: [channel('sms', { body: SMS }, 168), channel('email', null, 0)], warnings: [{ code: 'channel_without_recipients', field: 'email', requires_acknowledgement: false }] }),
  },
  'review-no-channel': {
    group: 'Review', name: 'No channel selected',
    campaign: reviewCampaign({ channels: [channel('sms', { body: SMS }, 168, { selected: false }), channel('email', null, 181, { selected: false })], lengths: [], blockers: [{ code: 'no_channel_selected', field: 'channels' }] }),
  },
  'review-expired': { group: 'Review', name: 'Count too old', campaign: reviewCampaign({ blockers: [{ code: 'snapshot_expired', field: 'audience' }] }) },
  'review-counted': { group: 'Review', name: 'Counted again', campaign: reviewCampaign({ snapshot: { ...reviewCampaign().snapshot!, change: { added: 12, removed: 8 } } }) },
  'review-nobody': {
    group: 'Review', name: 'Nobody matches',
    campaign: reviewCampaign({
      snapshot: { id: 45, matched: 0, customers: 5000, sms: 0, email: 0, counted_at: today(14, 2), expires_at: today(14, 17), change: null },
      channels: [channel('sms', { body: SMS }, 0), channel('email', EMAIL, 0)], lengths: [], blockers: [{ code: 'empty_audience', field: 'audience' }],
    }),
  },
  'review-plain': { group: 'Review', name: 'Nothing asked, long title', campaign: reviewCampaign({ history: [], assumptions: [], unsupported: [], title: LONG_GOAL, intent: { ...intent, message_goal: LONG_GOAL } }) },
  'review-html': {
    group: 'Review', name: 'Text that looks like HTML',
    campaign: reviewCampaign({ title: '<b>Bold</b> & <img src=x onerror=alert(1)>', channels: [channel('sms', { body: '<script>alert(1)</script> {{first_name}}' }, 168), channel('email', { subject: '<i>x</i>', body: '<a href="#">link</a>' }, 181)] }),
  },

  sending: { group: 'Delivery', name: 'Sending', campaign: sent('sending', [{ channel: 'sms', paused_until: null, counts: counts(82, 1, 1, 2, 6, 76) }, { channel: 'email', paused_until: null, counts: counts(124, 0, 0, 0, 9, 48) }]) },
  'sending-paused': { group: 'Delivery', name: 'Both channels paused', campaign: sent('sending', [{ channel: 'sms', paused_until: inMinutes(5), counts: counts(82, 1, 1, 2, 0, 82) }, { channel: 'email', paused_until: inMinutes(0.5), counts: counts(124, 0, 0, 0, 0, 57) }]) },
  'sending-interrupted': { group: 'Delivery', name: 'Live updates interrupted', interrupted: true, campaign: sent('sending', [{ channel: 'sms', paused_until: null, counts: counts(82, 1, 1, 2, 6, 76) }]) },
  finished: { group: 'Delivery', name: 'Finished, some not confirmed', campaign: sent('completed', [{ channel: 'sms', paused_until: null, counts: counts(159, 4, 3, 2, 0, 0) }, { channel: 'email', paused_until: null, counts: counts(180, 1, 0, 0, 0, 0) }]) },
  'finished-all': { group: 'Delivery', name: 'Finished, all accepted, one channel', campaign: sent('completed', [{ channel: 'sms', paused_until: null, counts: counts(168, 0, 0, 0, 0, 0) }], { channels: [channel('sms', { body: SMS }, 168), channel('email', EMAIL, 181, { selected: false })] }) },
}

export function campaignList(open?: Campaign): CampaignListItem[] {
  const item = (id: string, title: string, status: CampaignListItem['status'], unknown_count = 0): CampaignListItem => ({ id, title, status, created_at: today(9, 0), unknown_count })
  return [
    ...(open ? [{ id: open.id, title: open.title, status: open.status, created_at: open.created_at, unknown_count: open.delivery.reduce((n, d) => n + d.counts.unknown, 0) }] : []),
    item('b', 'Share our winter brewing guide', 'completed', 5),
    item('c', 'Hafta sonu kahve tadımına davet et', 'sending'),
    item('d', 'Announce our new coffee collection', 'completed'),
  ]
}

/** Invented problems at the fields of a request. It does not check the values. */
export function sampleProblems(action: Action): Problem[] {
  const rule = action.type === 'edit' ? action.rule : action.type === 'answer' ? action.submission.rule : undefined
  const problems: Problem[] = []
  if (rule?.scope === 'SEGMENT') {
    if (!rule.conditions?.length) problems.push({ code: 'empty_rule', field: 'conditions' })
    rule.conditions?.forEach((c, i) => {
      if (c.type === 'city') problems.push({ code: 'missing_value', field: `conditions[${i}].in` })
      else if (c.type === 'total_spent') problems.push({ code: 'invalid_range', field: `conditions[${i}].min` })
      else problems.push({ code: 'out_of_range', field: `conditions[${i}].within_days`, meta: { min: 1, max: 3650 } })
    })
  }
  if (action.type === 'edit' && action.intent) problems.push({ code: 'percentage_not_allowed', field: 'intent.message_goal' })
  return problems.length > 0 ? problems : [{ code: 'unknown_value', field: 'something_new' }]
}
