import { ApiError, UNREACHABLE } from '../api/error'
import type { ChannelState, Channel, Problem, Warning } from '../api/types'
import type { IconName } from '../components/icons'
import { channelOf } from '../logic/fields'
import { count, join, number } from './format'
import { channelWord } from './names'

/** What a button of a notice does. */
export interface Fix {
  do: 'write' | 'shorten' | 'edit' | 'count_again' | 'audience' | 'keep'
  label: string
  icon: IconName
}

export interface ProblemText {
  title: string
  detail?: string
  fixes: Fix[]
}

export const FIX = {
  write: { do: 'write', label: 'Write with AI', icon: 'spark' },
  writeAgain: { do: 'write', label: 'Write again', icon: 'spark' },
  tryAgain: { do: 'write', label: 'Try again', icon: 'redo' },
  shorten: { do: 'shorten', label: 'Shorten with AI', icon: 'spark' },
  keep: { do: 'keep', label: 'Keep text', icon: 'check' },
  edit: { do: 'edit', label: 'Edit', icon: 'edit' },
  writeMyself: { do: 'edit', label: 'Write myself', icon: 'edit' },
  editAudience: { do: 'audience', label: 'Edit audience', icon: 'people' },
  countAgain: { do: 'count_again', label: 'Count again', icon: 'redo' },
} satisfies Record<string, Fix>

const num = (p: Problem, key: string): number | undefined => {
  const value = p.meta?.[key]
  return typeof value === 'number' ? value : undefined
}
const words = (p: Problem, key: string): string[] => {
  const value = p.meta?.[key]
  return Array.isArray(value) ? value.filter((v) => typeof v === 'string') : []
}

const VARIABLES = 'Use {{first_name}}, {{last_name}} or {{city}}.'

const general = (p: Problem): ProblemText => ({
  title: 'Something needs your attention',
  ...(p.field && { detail: `It is about “${p.field}”.` }),
  fixes: [],
})

/** Text for a problem that prevents the approval. */
export function blockerText(p: Problem): ProblemText {
  const channel = channelOf(p.field)
  const name = channel ? channelWord[channel] : 'message'
  const part = p.field === 'email.subject' ? 'email subject' : p.field === 'email.body' ? 'email message' : `${name} text`
  switch (p.code) {
    case 'content_missing':
      return { title: `The ${part} is missing`, detail: 'Write it, or turn this channel off.', fixes: [FIX.write, FIX.writeMyself] }
    case 'content_too_long': {
      const over = num(p, 'over_by'), affected = num(p, 'affected_recipients'), longest = num(p, 'longest'), limit = num(p, 'limit')
      const what = p.field === 'email.subject' ? 'subject' : name
      const detail = [
        affected !== undefined && count(affected, 'recipient'),
        longest !== undefined && limit !== undefined && `Longest ${what} ${number(longest)}/${number(limit)}`,
      ].filter(Boolean)
      return {
        title: over === undefined ? `The ${part} is too long` : `${count(over, 'character')} over the limit`,
        ...(detail.length > 0 && { detail: detail.join(' · ') }),
        fixes: [FIX.shorten, FIX.edit],
      }
    }
    case 'content_empty': {
      const affected = num(p, 'affected_recipients')
      return {
        title: `The ${part} is empty for ${affected === undefined ? 'some recipients' : count(affected, 'recipient')}`,
        detail: 'It contains only a variable that has no value for them. Add some text.',
        fixes: [FIX.edit],
      }
    }
    case 'unknown_variable': {
      const values = words(p, 'values').map((v) => `“${v}”`)
      return {
        title: 'Unknown variable',
        detail: values.length > 0 ? `${join(values)} can’t be used. ${VARIABLES}` : VARIABLES,
        fixes: [FIX.edit],
      }
    }
    case 'control_character':
      return { title: `The ${part} contains an invisible character`, detail: 'Type the text again instead of pasting it.', fixes: [FIX.edit] }
    case 'subject_not_one_line':
      return { title: 'The subject has more than one line', detail: 'Remove the line break.', fixes: [FIX.edit] }
    case 'content_stale':
      return { title: `This ${name} is outdated`, detail: 'The audience or the message details changed after it was written.', fixes: [FIX.writeAgain, FIX.keep] }
    case 'generation_in_progress':
      return { title: `Writing ${name}…`, detail: 'You can leave this page. Writing continues.', fixes: [] }
    case 'no_channel_selected':
      return { title: 'No channel selected', detail: 'Turn on SMS or email to continue.', fixes: [] }
    case 'no_eligible_recipients':
      return { title: 'No recipients', detail: 'None of the matching customers can receive the selected channels.', fixes: [FIX.editAudience] }
    case 'empty_audience':
      return { title: 'No customers match this audience', detail: 'Change or remove a condition.', fixes: [FIX.editAudience] }
    case 'snapshot_expired':
      return { title: 'The audience count is too old', detail: 'It was counted more than 15 minutes ago.', fixes: [FIX.countAgain] }
  }
  return general(p)
}

/** Text for a warning. Whether it must be accepted is only in `requires_acknowledgement`. */
export function warningText(w: Warning): ProblemText {
  const channel = channelOf(w.field)
  const name = channel ? channelWord[channel] : 'message'
  const optional = w.requires_acknowledgement ? '' : ' This won’t block approval.'
  const offer = num(w, 'offer')
  switch (w.code) {
    case 'large_audience': {
      const share = num(w, 'share')
      return { title: share === undefined ? 'This audience is very large' : `This audience matches ${Math.round(share * 100)}% of all customers`, fixes: [FIX.editAudience] }
    }
    case 'channel_without_recipients':
      return { title: 'No recipients', detail: `None of the matching customers can receive ${name}. No ${name} will be sent.`, fixes: [] }
    case 'offer_mismatch':
      return offer === 0
        ? { title: `The ${name} mentions a percentage`, detail: `This campaign has no offer.${optional}`, fixes: [FIX.edit] }
        : { title: `Check the percentage in the ${name}`, detail: `${offer === undefined ? 'It differs from the confirmed offer.' : `The confirmed offer is ${offer}%.`}${optional}`, fixes: [FIX.edit] }
    case 'offer_missing':
      return { title: `The ${name} doesn’t mention the ${offer === undefined ? '' : `${offer}% `}offer`, detail: optional.trim(), fixes: [FIX.edit] }
  }
  return general(w)
}

export interface ErrorText {
  title: string
  detail: string
}

/** Why the brief could not be read. */
export function analysisErrorText(p: Problem | null): ErrorText {
  const saved = 'Your brief is saved.'
  switch (p?.code) {
    case 'timeout':
      return { title: 'The AI did not answer in time', detail: saved }
    case 'invalid_output':
      return { title: 'The AI result could not be used', detail: saved }
    case 'llm_error':
      return { title: 'The AI gave no answer', detail: saved }
    case 'interrupted':
      return { title: 'Reading was interrupted', detail: saved }
  }
  return { title: 'The brief could not be read', detail: saved }
}

/** Why a text could not be written. */
export function generationErrorText(p: Problem, channel: Channel): string {
  switch (p.code) {
    case 'timeout':
      return 'The AI did not answer in time.'
    case 'invalid_output':
      return `The AI wrote an ${channelWord[channel]} that did not pass our checks.`
    case 'llm_error':
      return 'The AI gave no answer.'
    case 'interrupted':
      return 'Writing was interrupted.'
  }
  return 'Something went wrong.'
}

/** Why a change of the marketer was not accepted. */
export function errorText(error: unknown): ErrorText {
  switch (error instanceof ApiError ? error.problem.code : '') {
    case UNREACHABLE:
      return { title: 'The server can’t be reached', detail: 'Nothing you saved is lost. Try again.' }
    case 'invalid_input':
      return { title: 'Some values can’t be used', detail: 'Nothing was saved.' }
    case 'version_conflict':
      return { title: 'This campaign changed somewhere else', detail: 'Your change is not saved.' }
    case 'stale_answers':
      return { title: 'These questions have changed', detail: 'Your answers were not sent.' }
    case 'snapshot_expired':
      return { title: 'The audience count is too old to approve', detail: 'Nothing was sent. Count again.' }
    case 'already_approved':
      return { title: 'This campaign was already approved with different content', detail: 'Nothing else was sent.' }
    case 'campaign_locked':
      return { title: 'This campaign is approved', detail: 'It can no longer be changed.' }
    case 'wrong_status':
      return { title: 'This is no longer possible', detail: 'The campaign has moved on. Your change is not saved.' }
    case 'generation_in_progress':
      return { title: 'The AI is writing this text', detail: 'Your change is not saved. Try again when the text is ready.' }
    case 'channel_not_selected':
      return { title: 'This channel is off', detail: 'Turn it on first.' }
    case 'payload_mismatch':
      return { title: 'Something changed before you approved', detail: 'Nothing was sent. Check the campaign and approve again.' }
    case 'approval_blocked':
      return { title: 'This campaign can’t be approved yet', detail: 'Nothing was sent. Fix the issues first.' }
    case 'acknowledgement_required':
      return { title: 'A warning must be accepted first', detail: 'Nothing was sent. Check the warnings and approve again.' }
    case 'internal_error':
      return { title: 'The server had a problem', detail: 'Your last change may not be saved. Try again.' }
    case 'not_found':
      return { title: 'This campaign does not exist', detail: 'Start a new campaign.' }
  }
  return { title: 'Your last change is not saved', detail: 'Try again.' }
}

/**
 * Without an answer nobody knows whether the campaign was approved, so this never
 * says that it failed. The page shows the result as soon as it can load the campaign.
 */
export function approvalErrorText(error: unknown): ErrorText {
  const code = error instanceof ApiError ? error.problem.code : ''
  if (code === UNREACHABLE || code === 'internal_error')
    return { title: 'Checking whether it was approved', detail: 'The server did not answer. You can approve again: nothing is sent twice.' }
  return errorText(error)
}

/** What is wrong with the answer to one question. */
export function answerErrorText(p: Problem): string {
  switch (p.code) {
    case 'missing_value':
      return 'This question needs an answer.'
    case 'too_long':
      return 'Your answer is too long.'
    case 'last_round':
      return 'Choose one of the answers. This is the last round.'
    case 'control_character':
      return 'Your answer contains an invisible character. Type it again instead of pasting it.'
  }
  return 'This answer can’t be used. Choose another one.'
}

const CHANGED: Partial<Record<string, string>> = { audience: 'audience', offer: 'offer', tone: 'tone', language: 'language', message_goal: 'message goal' }
/** The marketer needs this to decide whether a text still fits. */
export function staleText(channel: Channel, changed: NonNullable<ChannelState['stale']>['changed'] | undefined): string {
  const names = (changed ?? []).flatMap((c) => CHANGED[c] ?? [])
  return `The ${names.length > 0 ? join(names) : 'audience or the message details'} changed after this ${channelWord[channel]} was written.`
}
