import type { ApiError } from '../api/error'
import type { Action, Campaign, Condition, Intent, Rule } from '../api/types'

const OUTDATED = ['version_conflict', 'stale_answers', 'wrong_status', 'campaign_locked']
/** An error that only says that the screen was out of date is none if the change is there. */
export const wasSaved = (e: ApiError, action: Action) => !!e.campaign && OUTDATED.includes(e.problem.code) && isSaved(e.campaign, action)

/**
 * Says whether a campaign already contains a change. After a lost answer, the same
 * change is sent again and the server reports a conflict, but it was saved.
 */
export function isSaved(c: Campaign, action: Action): boolean {
  switch (action.type) {
    case 'edit':
      return (
        (!action.rule || (c.rule !== null && ruleKey(c.rule) === ruleKey(action.rule))) &&
        (!action.intent || (c.intent !== null && intentKey(c.intent) === intentKey(action.intent)))
      )
    case 'save_message': {
      const stored = c.channels.find((s) => s.channel === action.channel)?.message
      return !!stored && stored.body === action.message.body && (stored.subject ?? '') === (action.message.subject ?? '')
    }
    case 'select_channels': {
      const selected = c.channels.filter((s) => s.selected).map((s) => s.channel)
      return selected.length === action.channels.length && selected.every((s) => action.channels.includes(s))
    }
    case 'answer': {
      const { submission } = action
      const round = c.history.find((r) => r.clarification.id === submission.clarification_id)
      return !!round && answersKey(round.submission.answers) === answersKey(submission.answers) && optionalRule(round.submission.rule) === optionalRule(submission.rule)
    }
  }
  return false
}

const optionalRule = (rule: Rule | undefined) => (rule ? ruleKey(rule) : '')
/** The database changes the order of fields, and the server that of conditions. */
const ruleKey = (rule: Rule) => JSON.stringify([rule.scope, (rule.conditions ?? []).map(conditionKey).sort()])
const conditionKey = (c: Condition) => JSON.stringify([c.type, [...(c.in ?? [])].sort(), c.within_days ?? null, c.min ?? null, c.max ?? null])
/** The server stores the goal in NFC and with single spaces. */
const intentKey = (i: Intent) =>
  JSON.stringify([i.offer.type, i.offer.value ?? null, i.tone, i.language, i.message_goal.normalize('NFC').trim().replace(/\s+/g, ' ')])
const answersKey = (answers: { question: string; option?: string; text?: string }[]) =>
  JSON.stringify(answers.map((a) => [a.question, a.option ?? null, a.text ?? null]).sort())
