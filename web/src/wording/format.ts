const numbers = new Intl.NumberFormat('en-US')
const clock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' })
const dayAndClock = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })

export const number = (n: number) => numbers.format(n)

/** "1 customer", "1,102 customers" */
export const count = (n: number, one: string, many = one + 's') => `${number(n)} ${n === 1 ? one : many}`

/** "14:06", and with the day if it was not today. */
export function time(iso: string): string {
  const date = new Date(iso)
  return date.toDateString() === new Date().toDateString() ? clock.format(date) : dayAndClock.format(date)
}

/** "SMS", "SMS and email" */
export const join = (words: string[]) =>
  words.length < 2 ? (words[0] ?? '') : `${words.slice(0, -1).join(', ')} and ${words.at(-1)}`
