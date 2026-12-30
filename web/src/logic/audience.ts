import type { Assumption, Condition, Problem, Rule } from '../api/types'
import { parseAmount } from './amount'
import { findProvince } from './cities'

const DAYS = ['abandoned_cart', 'added_to_cart', 'purchased', 'not_purchased', 'signed_up']
export const TYPES = ['city', 'abandoned_cart', 'added_to_cart', 'purchased', 'not_purchased', 'total_spent', 'signed_up']
export const usesDays = (type: string) => DAYS.includes(type)

/** A condition as it is typed. */
export interface ConditionDraft {
  type: string
  in: string[]
  /** Typed, but not added yet. */
  city: string
  days: string
  min: string
  max: string
  /** A type this form does not know. It is sent back as it was. */
  unknown?: Condition
}

export interface AudienceDraft {
  scope: Rule['scope']
  conditions: ConditionDraft[]
}

/** What is wrong, by the field of the form, such as "purchased.within_days". */
export type FieldProblems = Record<string, Problem>

const typed = (n: number | undefined) => (n === undefined ? '' : Number.isInteger(n) ? n.toLocaleString('en-US') : n.toLocaleString('en-US', { minimumFractionDigits: 2 }))

export function toAudienceDraft(rule: Rule | null): AudienceDraft {
  return {
    scope: rule?.scope ?? 'SEGMENT',
    conditions: (rule?.conditions ?? []).map((c) => ({
      type: c.type,
      in: [...(c.in ?? [])],
      city: '',
      days: c.within_days === undefined ? '' : String(c.within_days),
      min: typed(c.min),
      max: typed(c.max),
      ...(!TYPES.includes(c.type) && { unknown: c }),
    })),
  }
}

export const unusedTypes = (draft: AudienceDraft) => TYPES.filter((type) => !draft.conditions.some((c) => c.type === type))

export function addCondition(draft: AudienceDraft, type: string) {
  draft.conditions.push({ type, in: [], city: '', days: '', min: '', max: '' })
}

/** Whole numbers only. A longer one would not reach the server as a number of digits. */
export const wholeNumber = (text: string): number | null => (/^\d{1,9}$/.test(text.trim()) ? Number(text) : null)

/**
 * The rule for the server. `problems` has what is missing and what a rule cannot
 * express, such as "20 00" as an amount. Every limit is checked by the server.
 *
 * All customers are never the result of missing conditions. Only the scope says so.
 */
export function toRule(draft: AudienceDraft): { rule: Rule; problems: FieldProblems } {
  const problems: FieldProblems = {}
  if (draft.scope === 'ALL_CUSTOMERS') return { rule: { scope: 'ALL_CUSTOMERS', conditions: [] }, problems }

  if (draft.conditions.length === 0) problems.conditions = { code: 'empty_rule' }
  const conditions = draft.conditions.map((c): Condition => {
    if (c.unknown) return c.unknown
    const type = c.type as Condition['type'] // one of TYPES, because the others are unknown
    if (c.type === 'city') {
      const city = findProvince(c.city)
      if (c.city.trim() && !city) problems['city.in'] = { code: 'unknown_city', meta: { value: c.city.trim() } }
      else if (c.in.length === 0 && !city) problems['city.in'] = { code: 'missing_value' }
      return { type, in: city && !c.in.includes(city) ? [...c.in, city] : [...c.in] }
    }
    if (c.type === 'total_spent') {
      const condition: Condition = { type }
      if (!c.min.trim() && !c.max.trim()) problems['total_spent.min'] = { code: 'missing_value' }
      for (const side of ['min', 'max'] as const) {
        const amount = parseAmount(c[side])
        if (amount === 'malformed') problems[`total_spent.${side}`] = { code: 'invalid_amount' }
        else if (amount !== 'empty') condition[side] = amount
      }
      return condition
    }
    const days = wholeNumber(c.days)
    if (days === null) {
      problems[`${c.type}.within_days`] = { code: 'not_whole' }
      return { type }
    }
    return { type, within_days: days }
  })
  return { rule: { scope: 'SEGMENT', conditions }, problems }
}

/**
 * The field of the form for a field of the server, such as "conditions[2].in[0]". The
 * numbers are those of the rule that was sent. null: it is not in this form.
 */
export function audienceKey(field: string | undefined, draft: AudienceDraft): string | null {
  if (field === 'conditions') return field
  const [, index, value] = /^conditions\[(\d+)\](?:\.(\w+))?/.exec(field ?? '') ?? []
  const type = draft.conditions[Number(index)]?.type
  if (type === undefined) return null
  return value === undefined || value === 'type' ? type : `${type}.${value}`
}

/** Says whether a value nobody wrote is still in this condition. */
export function isAssumed(c: ConditionDraft, assumptions: Assumption[]): boolean {
  const values: Record<string, unknown[]> = { in: c.in, within_days: [wholeNumber(c.days)], min: [parseAmount(c.min)], max: [parseAmount(c.max)] }
  return assumptions.some((a) => a.condition === c.type && values[a.field]?.includes(a.value))
}
