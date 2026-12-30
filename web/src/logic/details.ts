import type { Intent } from '../api/types'
import { wholeNumber, type FieldProblems } from './audience'

/** The message details as they are typed. An empty choice was not made yet. */
export interface DetailsDraft {
  offer: '' | Intent['offer']['type']
  percent: string
  tone: string
  language: '' | Intent['language']
  goal: string
}

export function toDetailsDraft(intent: Intent | null): DetailsDraft {
  return {
    offer: intent?.offer.type ?? '',
    percent: intent?.offer.value === undefined ? '' : String(intent.offer.value),
    tone: intent?.tone ?? '',
    language: intent?.language ?? '',
    goal: intent?.message_goal ?? '',
  }
}

/** The intent for the server, or null with everything that is missing or cannot be sent. */
export function toIntent(draft: DetailsDraft): { intent: Intent | null; problems: FieldProblems } {
  const problems: FieldProblems = {}
  const percent = wholeNumber(draft.percent)
  if (draft.offer === '') problems['intent.offer'] = { code: 'missing_value' }
  if (draft.offer === 'percent' && percent === null) problems['intent.offer.value'] = { code: 'not_whole' }
  if (draft.tone === '') problems['intent.tone'] = { code: 'missing_value' }
  if (draft.language === '') problems['intent.language'] = { code: 'missing_value' }
  if (draft.goal.trim() === '') problems['intent.message_goal'] = { code: 'missing_value' }
  if (draft.offer === '' || draft.language === '' || Object.keys(problems).length > 0) return { intent: null, problems }
  return {
    intent: {
      offer: draft.offer === 'percent' ? { type: 'percent', value: percent! } : { type: 'none' },
      tone: draft.tone as Intent['tone'], // the server refuses one it does not know
      language: draft.language,
      message_goal: draft.goal,
    },
    problems,
  }
}

const FIELDS = ['intent.offer', 'intent.offer.type', 'intent.offer.value', 'intent.tone', 'intent.language', 'intent.message_goal']
/** The field of the form for a field of the server. null: it is not in this form. */
export const detailsKey = (field: string | undefined): string | null => (field !== undefined && FIELDS.includes(field) ? field : null)
