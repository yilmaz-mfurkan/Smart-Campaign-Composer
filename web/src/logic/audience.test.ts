import { expect, test } from 'vitest'
import type { Assumption, Condition, Rule } from '../api/types'
import { addCondition, audienceKey, isAssumed, toAudienceDraft, toRule, unusedTypes } from './audience'

const rule: Rule = {
  scope: 'SEGMENT',
  conditions: [{ type: 'city', in: ['İzmir'] }, { type: 'total_spent', min: 2000.5 }, { type: 'purchased', within_days: 60 }],
}

test('a rule comes back unchanged', () => {
  expect(toRule(toAudienceDraft(rule))).toEqual({ rule, problems: {} })
})
test('all customers have no conditions, but the form keeps them', () => {
  const draft = toAudienceDraft(rule)
  draft.scope = 'ALL_CUSTOMERS'
  expect(toRule(draft).rule).toEqual({ scope: 'ALL_CUSTOMERS', conditions: [] })
  draft.scope = 'SEGMENT'
  expect(toRule(draft).rule).toEqual(rule)
})
test('an error in a condition does not matter for all customers', () => {
  const draft = toAudienceDraft({ scope: 'ALL_CUSTOMERS' })
  addCondition(draft, 'purchased')
  expect(toRule(draft).problems).toEqual({})
})
test('without conditions it is an error and never becomes all customers', () => {
  expect(toRule(toAudienceDraft(null))).toEqual({ rule: { scope: 'SEGMENT', conditions: [] }, problems: { conditions: { code: 'empty_rule' } } })
})
test('everything that is missing is reported at once', () => {
  const draft = toAudienceDraft(null)
  for (const type of ['city', 'total_spent', 'signed_up']) addCondition(draft, type)
  expect(toRule(draft).problems).toEqual({
    'city.in': { code: 'missing_value' }, 'total_spent.min': { code: 'missing_value' }, 'signed_up.within_days': { code: 'not_whole' },
  })
})
test('an unknown condition is kept as it is and never dropped', () => {
  const strange = { type: 'loyalty_level', min: 3 } as unknown as Condition
  expect(toRule(toAudienceDraft({ scope: 'SEGMENT', conditions: [strange] })).rule.conditions).toEqual([strange])
})

test('a city that was typed but not added is added', () => {
  const draft = toAudienceDraft(rule)
  draft.conditions[0]!.city = 'istanbul'
  expect(toRule(draft).rule.conditions![0]).toEqual({ type: 'city', in: ['İzmir', 'İstanbul'] })
  draft.conditions[0]!.city = 'izmir'
  expect(toRule(draft).rule.conditions![0]).toEqual({ type: 'city', in: ['İzmir'] })
})
test('an unknown city is an error and is not dropped', () => {
  const draft = toAudienceDraft(rule)
  draft.conditions[0]!.city = 'Paris'
  expect(toRule(draft).problems).toEqual({ 'city.in': { code: 'unknown_city', meta: { value: 'Paris' } } })
})
test('all malformed numbers are reported at their own fields', () => {
  const draft = toAudienceDraft(rule)
  draft.conditions[1]!.min = '20 00'
  draft.conditions[2]!.days = '30.5'
  expect(toRule(draft).problems).toEqual({ 'total_spent.min': { code: 'invalid_amount' }, 'purchased.within_days': { code: 'not_whole' } })
  draft.conditions[2]!.days = ''
  expect(toRule(draft).problems['purchased.within_days']).toEqual({ code: 'not_whole' })
})
test('limits are left to the server', () => {
  const draft = toAudienceDraft(rule)
  draft.conditions[1]!.max = '1'
  draft.conditions[2]!.days = '99999'
  expect(toRule(draft).problems).toEqual({})
})
test('each type is offered once', () => {
  const draft = toAudienceDraft(rule)
  expect(unusedTypes(draft)).toEqual(['abandoned_cart', 'added_to_cart', 'not_purchased', 'signed_up'])
})

test('a problem of the server belongs to the field of the condition with that number', () => {
  const draft = toAudienceDraft(rule)
  expect(audienceKey('conditions[2].within_days', draft)).toBe('purchased.within_days')
  expect(audienceKey('conditions[0].in[1]', draft)).toBe('city.in')
  expect(audienceKey('conditions[1]', draft)).toBe('total_spent')
  expect(audienceKey('conditions[1].type', draft)).toBe('total_spent')
  expect(audienceKey('conditions', draft)).toBe('conditions')
  for (const unknown of ['conditions[9].min', 'audience_scope', 'intent.tone', undefined]) expect(audienceKey(unknown, draft)).toBeNull()
})

test('a value is assumed only while it is unchanged', () => {
  const list: Assumption[] = [
    { condition: 'purchased', field: 'within_days', value: 60 }, { condition: 'city', field: 'in', value: 'İzmir' }, { condition: 'total_spent', field: 'min', value: 2000.5 },
  ]
  const { conditions } = toAudienceDraft(rule)
  expect(conditions.map((c) => isAssumed(c, list))).toEqual([true, true, true])
  conditions[2]!.days = '61'
  conditions[1]!.min = '3.000'
  conditions[0]!.in = ['Ankara']
  expect(conditions.map((c) => isAssumed(c, list))).toEqual([false, false, false])
  conditions[1]!.min = '2.000,50' // the same amount
  expect(isAssumed(conditions[1]!, list)).toBe(true)
})
