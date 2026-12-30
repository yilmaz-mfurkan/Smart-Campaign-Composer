import type { Assumption, Condition, Rule } from '../api/types'
import { count } from './format'

/** A piece of a sentence. The main values are strong. Never HTML. */
export interface Part {
  text: string
  strong?: boolean
}

const lira = new Intl.NumberFormat('en-US')
const liraAndKurus = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2 })
export const amount = (n: number) => (Number.isInteger(n) ? lira : liraAndKurus).format(n)

const strong = (text: string): Part => ({ text, strong: true })
const last = (days: number | undefined) =>
  days === undefined ? strong('unknown period') : strong(`last ${count(days, 'day')}`)

const ORDER = ['city', 'abandoned_cart', 'added_to_cart', 'purchased', 'not_purchased', 'total_spent', 'signed_up']

function sentence(c: Condition): Part[] {
  switch (c.type) {
    case 'city':
      return [strong((c.in ?? []).join(' or '))]
    case 'abandoned_cart':
      return [{ text: 'Added to cart in the ' }, last(c.within_days), { text: ', no purchase since' }]
    case 'added_to_cart':
      return [{ text: 'Added to cart in the ' }, last(c.within_days)]
    case 'purchased':
      return [{ text: 'Purchased in the ' }, last(c.within_days)]
    case 'not_purchased':
      return [{ text: 'No purchase in the ' }, last(c.within_days)]
    case 'signed_up':
      return [{ text: 'Signed up in the ' }, last(c.within_days)]
    case 'total_spent':
      if (c.min !== undefined && c.max !== undefined)
        return [{ text: 'Spent ' }, strong(`${amount(c.min)} to ${amount(c.max)} TL`)]
      if (c.min !== undefined) return [{ text: 'Spent at least ' }, strong(`${amount(c.min)} TL`)]
      if (c.max !== undefined) return [{ text: 'Spent at most ' }, strong(`${amount(c.max)} TL`)]
  }
  // Leaving it out would make the audience look larger than it is.
  return [{ text: `Another condition (${c.type})` }]
}

/** Conditions as one sentence. An empty list is nothing here and never "all customers". */
export function conditionsText(conditions: Condition[]): Part[] {
  const place = (c: Condition) => (ORDER.includes(c.type) ? ORDER.indexOf(c.type) : ORDER.length)
  return [...conditions]
    .sort((a, b) => place(a) - place(b))
    .flatMap((c, i) => (i > 0 ? [{ text: ' · ' }, ...sentence(c)] : sentence(c)))
}

export function ruleText(rule: Rule): Part[] {
  if (rule.scope === 'ALL_CUSTOMERS') return [strong('All customers'), { text: ', without conditions' }]
  return rule.conditions?.length ? conditionsText(rule.conditions) : [{ text: 'No conditions' }]
}

/**
 * One side of an audience that changed. It has only what differs, so without
 * conditions it means "without this condition". The others still apply.
 */
export function sideText(conditions: Condition[] | undefined, other: Condition[] | undefined): Part[] {
  if (conditions?.length) return conditionsText(conditions)
  return other?.length ? [{ text: 'Without ' }, ...conditionsText(other)] : [{ text: 'Without this condition' }]
}

export function assumptionText({ field, value }: Assumption): string {
  switch (field) {
    case 'within_days':
      return `the last ${count(Number(value), 'day')}`
    case 'min':
      return `at least ${amount(Number(value))} TL`
    case 'max':
      return `at most ${amount(Number(value))} TL`
  }
  return String(value)
}
