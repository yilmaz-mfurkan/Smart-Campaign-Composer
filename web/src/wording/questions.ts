import type { Option, Question, Submission } from '../api/types'
import { conditionsText, ruleText, sideText, type Part } from './rule'

export interface QuestionText {
  heading: string
  about?: string
}

export interface OptionText {
  label: string
  /** Conditions of this option as a sentence, if the label does not say them. */
  sentence?: Part[]
  tag?: string
  detail?: string
}

const quoted = (list: string[]) => list.map((c) => `“${c}”`)
const or = (list: string[]) => (list.length < 2 ? (list[0] ?? '') : `${list.slice(0, -1).join(', ')} or ${list.at(-1)}`)

/** Questions of the AI have their own text. Those of the backend have a code. */
export function questionText(q: Question): QuestionText {
  const about = q.quote ? { about: `About “${q.quote}” in your brief.` } : {}
  if (q.text) return { heading: q.text, ...about }
  switch (q.code) {
    case 'no_conditions':
      return { heading: 'Who should receive this?', about: 'We found no audience in your brief that we can select.' }
    case 'conditions_changed':
      return { heading: 'Which audience do you want?', about: 'After your last answers, the AI read the audience differently. Nothing has changed yet.' }
    case 'confirm_understanding':
      return { heading: 'Is this what you meant?', about: 'Check what was understood before you continue.' }
    case 'offer_unclear':
      return { heading: 'What is the offer?', ...about }
    case 'criteria_not_supported':
      return {
        heading: q.criteria && q.criteria.length > 1 ? 'Some parts of your brief can’t be used' : 'One part of your brief can’t be used',
        about: q.criteria?.length ? `We can’t select customers by ${or(quoted(q.criteria))}.` : 'We can’t select customers by it.',
      }
  }
  return { heading: 'One more question about your campaign', ...about }
}

const EVERYONE = 'Everyone matches, without any condition. You confirm the large audience before you approve.'

export function optionText(q: Question, o: Option): OptionText {
  const index = q.options.indexOf(o)
  const detail = o.detail ? { detail: o.detail } : {}
  if (o.label) return { label: o.label, ...detail }
  switch (o.code) {
    case 'all_customers':
      // On this side, the ID says "all" and only the place says which one it is.
      return { label: 'All customers', detail: EVERYONE, ...(q.code === 'conditions_changed' && { tag: index === 0 ? 'Earlier' : 'New' }) }
    case 'keep_earlier':
    case 'use_new':
      return {
        label: o.code === 'keep_earlier' ? 'Keep the earlier audience' : 'Use the new audience',
        sentence: sideText(o.conditions, q.options.find((other) => other !== o)?.conditions),
      }
    case 'confirmed':
      return { label: 'Yes, continue' }
    case 'flat_discount':
      return { label: o.percent ? `A flat ${o.percent}% off` : 'A flat discount' }
    case 'no_offer_in_text':
      return { label: 'No percentage in the messages' }
    case 'continue_without':
      return { label: 'Continue without this', detail: 'This part of your brief will be ignored.' }
  }
  return { label: `Option ${index + 1}`, ...detail, ...(o.conditions?.length && { sentence: conditionsText(o.conditions) }) }
}

const plain = (parts: Part[]) => parts.map((p) => p.text).join('')

/** What was answered to a question of an earlier round. */
export function answerText(q: Question, s: Submission): string {
  const answer = s.answers.find((a) => a.question === q.id)
  if (answer?.text) return `“${answer.text}”`
  const option = q.options.find((o) => o.id === answer?.option)
  if (option) {
    const { label, sentence } = optionText(q, option)
    return sentence ? `${label}: ${plain(sentence)}` : label
  }
  if (s.rule && q.kind === 'audience') return `You set the audience: ${plain(ruleText(s.rule))}`
  return 'No answer'
}
