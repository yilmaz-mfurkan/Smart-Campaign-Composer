import type { Clarification, CombinationCount, Question, Round, Submission } from '../api/types'
import { length, LIMITS } from './text'

/** The marketer chose an option or writes an own text. Without an entry, nothing is chosen. */
export type Choice = { option: string } | { text: string }
export type Selection = Record<string, Choice | undefined>

/** Selects only what the API recommends, and nothing if the audience changed. */
export function initialSelection(c: Clarification): Selection {
  const selection: Selection = {}
  for (const q of c.questions) {
    const option = q.recommended?.option
    if (option !== undefined && q.code !== 'conditions_changed' && hasOption(q, option)) selection[q.id] = { option }
  }
  return selection
}

const hasOption = (q: Question, id: string) => q.options.some((o) => o.id === id)

/** Criteria that are not supported can only be left out, so they are confirmed. */
export function ownTextAllowed(c: Clarification, q: Question): boolean {
  return c.own_text_allowed && q.kind !== 'unsupported'
}

/** One possible answer is a checkbox. A single radio button would look already decided. */
export function isConfirmation(c: Clarification, q: Question): boolean {
  return q.options.length === 1 && !ownTextAllowed(c, q)
}

export const isOwnText = (choice: Choice | undefined): choice is { text: string } => !!choice && 'text' in choice

function isAnswered(q: Question, choice: Choice | undefined): boolean {
  if (!choice) return false
  if ('option' in choice) return hasOption(q, choice.option)
  return choice.text.trim() !== '' && length(choice.text) <= LIMITS.answer
}

export function openQuestions(c: Clarification, selection: Selection): Question[] {
  return c.questions.filter((q) => !isAnswered(q, selection[q.id]))
}

export function firstOpen(c: Clarification, selection: Selection): Question | undefined {
  return openQuestions(c, selection)[0]
}

export function answersOf(c: Clarification, selection: Selection): Submission {
  return {
    clarification_id: c.id,
    answers: c.questions.flatMap((q) => {
      const choice = selection[q.id]
      return choice ? [{ question: q.id, ...choice }] : []
    }),
  }
}

export const audienceQuestions = (c: Clarification) => c.questions.filter((q) => q.kind === 'audience')

/**
 * The count for the selected answers, or for another option of one question while the
 * other answers stay. null means that there is no number to show, which is not 0: a
 * question is open, an own text was not read yet, or the server left the combination out.
 */
export function countOf(
  c: Clarification,
  rows: CombinationCount[],
  selection: Selection,
  instead: Record<string, string> = {},
): CombinationCount | null {
  const wanted: Record<string, string> = {}
  for (const q of audienceQuestions(c)) {
    const choice = selection[q.id]
    if (isOwnText(choice)) return null
    // Confirming what was understood changes no condition, so it hides no number.
    const only = q.code === 'confirm_understanding' ? q.options[0]?.id : undefined
    const option = instead[q.id] ?? choice?.option ?? only
    if (option === undefined) return null
    wanted[q.id] = option
  }
  const ids = Object.keys(wanted)
  if (ids.length === 0) return null
  return rows.find((row) => ids.every((id) => row.choice[id] === wanted[id])) ?? null
}

/** Own texts that are typed for one set of questions. */
export interface Typed {
  id: string
  texts: string[]
}

export const typedTexts = (c: Clarification, selection: Selection): Typed => ({
  id: c.id,
  texts: Object.values(selection).flatMap((s) => (isOwnText(s) ? [s.text] : [])),
})

/** Those the server never got, because the questions were answered somewhere else. */
export function unsentTexts(typed: Typed, history: Round[]): string[] {
  const sent = history.filter((r) => r.clarification.id === typed.id).flatMap((r) => r.submission.answers.map((a) => a.text))
  return typed.texts.filter((text) => text.trim() !== '' && !sent.includes(text))
}
