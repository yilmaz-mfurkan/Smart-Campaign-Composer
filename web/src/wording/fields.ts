import type { Problem } from '../api/types'
import { number } from './format'

const DAYS = 'Enter whole days, from 1 to 3,650.'
const PERCENT = 'Enter a whole number from 1 to 100.'

/** What is wrong with one field of the audience or the message details. */
export function fieldText(key: string, p: Problem): string {
  const name = key.split('.').at(-1)
  switch (p.code) {
    case 'not_whole':
      return name === 'within_days' ? DAYS : PERCENT
    case 'out_of_range':
      return name === 'within_days' ? DAYS : name === 'value' ? PERCENT : 'Enter at most 10,000,000 TL.'
    case 'invalid_amount':
      return 'Enter an amount such as 2,000, 2.000 or 2,000.50.'
    case 'invalid_range':
      return 'The first amount must not be higher than the second.'
    case 'unknown_city':
      return typeof p.meta?.value === 'string' ? `“${p.meta.value}” is not in the list of provinces.` : 'Choose a city from the list of provinces.'
    case 'empty_rule':
      return 'Add at least one condition.'
    case 'percentage_not_allowed':
      return 'Enter percentages in the offer field, not here.'
    case 'control_character':
      return 'This text contains an invisible character. Type it again instead of pasting it.'
    case 'too_long':
      return typeof p.meta?.limit === 'number' ? `Use at most ${number(p.meta.limit)} characters.` : 'This text is too long.'
    case 'missing_value':
      switch (name) {
        case 'in':
          return 'Add at least one city.'
        case 'within_days':
          return DAYS
        case 'min':
          return 'Enter an amount. “At least 0 TL” alone would be everyone.'
        case 'offer':
          return 'Choose whether there is an offer.'
        case 'tone':
          return 'Choose a tone.'
        case 'language':
          return 'Choose a language.'
        case 'message_goal':
          return 'Enter a message goal.'
      }
  }
  return 'This value can’t be used.'
}
