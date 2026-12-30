// Every request to the API is in this folder. Components never call fetch or
// EventSource themselves.
import { ApiError, UNREACHABLE } from './error'
import type { Action, Campaign, CampaignListItem, Config, Problem } from './types'

export const BASE = '/api'
const TIME_LIMIT = 30_000

type Method = 'GET' | 'POST' | 'PATCH'

async function request<T>(method: Method, path: string, body?: unknown): Promise<T> {
  let response: Response
  let data: unknown
  try {
    response = await fetch(BASE + path, {
      method,
      signal: AbortSignal.timeout(TIME_LIMIT),
      ...(body !== undefined && { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
    })
    data = await response.json().catch(() => null)
  } catch {
    throw new ApiError(0, { code: UNREACHABLE })
  }
  if (response.ok && data !== null) return data as T
  const problem = problemOf(response.status, data)
  const { campaign, problems } = problem as { campaign?: Campaign; problems?: Problem[] }
  throw new ApiError(response.status, problem, campaign, problems)
}

/** The proxy answers with a page of its own if the API is not running. */
function problemOf(status: number, data: unknown): Problem {
  if (typeof data === 'object' && data !== null && 'code' in data && typeof data.code === 'string') return data as Problem
  return { code: status === 404 ? 'not_found' : status >= 500 ? UNREACHABLE : 'unexpected_response' }
}

export const getConfig = () => request<Config>('GET', '/config')
export const listCampaigns = () => request<CampaignListItem[]>('GET', '/campaigns')
export const pathOf = (id: string) => `/campaigns/${encodeURIComponent(id)}`
export const getCampaign = (id: string) => request<Campaign>('GET', pathOf(id))
export const createCampaign = (brief: string) => request<Campaign>('POST', '/campaigns', { brief })

/** Sends a change of the marketer and returns the campaign after it. */
export function send(id: string, action: Action): Promise<Campaign> {
  const [method, path, body] = requestOf(action)
  return request<Campaign>(method, pathOf(id) + path, body)
}

function requestOf(action: Action): [Method, path: string, body: unknown] {
  if (action.type === 'approve') return ['POST', '/approve', action.request]
  const { version } = action
  switch (action.type) {
    case 'analyze':
      return ['POST', '/analyze', { version }]
    case 'answer':
      return ['POST', '/answers', { version, ...action.submission }]
    case 'edit':
      return ['PATCH', '', { version, rule: action.rule, intent: action.intent }]
    case 'save_message':
      return ['PATCH', '', { version, channel: action.channel, message: action.message }]
    case 'select_channels':
      return ['PATCH', '', { version, channels: action.channels }]
    case 'write':
      return ['POST', `/content/${action.channel}`, { version, shorten: action.shorten }]
    case 'keep':
      return ['POST', `/content/${action.channel}/keep`, { version }]
    case 'count_again':
      return ['POST', '/snapshot', { version }]
  }
}
