import type { Campaign, Problem } from './types'

/** Used when no answer of the server arrived, so nobody knows what happened. */
export const UNREACHABLE = 'server_unreachable'

export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem
  /** The current state, if the server sent it with a conflict. */
  readonly campaign: Campaign | undefined

  constructor(status: number, problem: Problem, campaign?: Campaign) {
    super(problem.code) // no values, because errors reach the console
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
    this.campaign = campaign
  }
}
