// Every request to the API is in this folder. Components never call fetch or
// EventSource themselves. Changes and live updates follow with the contract.
import { ApiError, UNREACHABLE } from './error'
import type { Campaign, CampaignListItem, Config, Problem } from './types'

const BASE = '/api'
const TIME_LIMIT = 30_000

async function request<T>(method: 'GET' | 'POST', path: string, body?: unknown): Promise<T> {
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
export const getCampaign = (id: string) => request<Campaign>('GET', `/campaigns/${encodeURIComponent(id)}`)
export const createCampaign = (brief: string) => request<Campaign>('POST', '/campaigns', { brief })
